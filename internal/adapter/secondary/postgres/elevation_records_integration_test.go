//go:build integration

package postgres

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/port"
)

func TestElevationRecordsFollowMergedSummarySource(t *testing.T) {
	ctx, pool := requirePool(t)
	uid, opponent := seedUser(t), seedUser(t)
	start := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	var aid domain.ActivityID
	if err := pool.QueryRow(ctx, `INSERT INTO activities
		(user_id,type,start_time,end_time,elapsed_duration_s,moving_duration_s,distance_m,elevation_gain_m)
		VALUES ($1,'ride',$2,$3,1800,1800,10000,57) RETURNING id`,
		uid.UUID(), start, start.Add(30*time.Minute)).Scan(&aid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DELETE FROM activities WHERE id=$1", aid.UUID()) })
	addSource := func(externalID string) domain.SourceID {
		t.Helper()
		var sid domain.SourceID
		if err := pool.QueryRow(ctx, `INSERT INTO activity_sources
			(activity_id,user_id,provider,external_id,source_worker_name,source_worker_version,source_worker_package,parsed)
			VALUES ($1,$2,'garmin',$3,'test','1','test','{"has_stream":true}') RETURNING id`,
			aid.UUID(), uid.UUID(), externalID).Scan(&sid); err != nil {
			t.Fatal(err)
		}
		return sid
	}
	edge, watch := addSource("edge"), addSource("watch")
	repo := NewBestEffortRepo(pool)
	save := func(source domain.SourceID, metric domain.BestEffortMetric, value float64) {
		t.Helper()
		if err := repo.SaveEfforts(ctx, []domain.BestEffort{{
			ID: domain.BestEffortID(uuid.New()), ActivityID: aid, ActivitySourceID: source,
			UserID: uid, ActivityType: domain.ActivityTypeRide, Metric: metric,
			WindowKind: domain.BestEffortWindowDuration, WindowValue: 300,
			AchievedValue: value, DurationS: 300, Timestamp: start,
		}}); err != nil {
			t.Fatal(err)
		}
	}
	save(edge, domain.BestEffortMetricVAM, 192)
	save(watch, domain.BestEffortMetricVAM, 780)
	save(watch, domain.BestEffortMetricHeartRate, 160)
	bucket := domain.RecordBucket{ActivityType: domain.ActivityTypeRide, Metric: domain.BestEffortMetricVAM,
		WindowKind: domain.BestEffortWindowDuration, WindowValue: 300}
	assert := func(wantSource domain.SourceID, want float64) {
		t.Helper()
		efforts, err := repo.ListForActivity(ctx, aid)
		if err != nil || len(efforts) != 2 {
			t.Fatalf("activity efforts: %+v (%v)", efforts, err)
		}
		for _, effort := range efforts {
			switch effort.Metric {
			case domain.BestEffortMetricVAM:
				if effort.ActivitySourceID != wantSource || effort.AchievedValue != want {
					t.Fatalf("wrong elevation effort: %+v", effort)
				}
			case domain.BestEffortMetricHeartRate:
				if effort.ActivitySourceID != watch || effort.AchievedValue != 160 {
					t.Fatalf("watch heart rate lost: %+v", effort)
				}
			default:
				t.Fatalf("unexpected effort: %+v", effort)
			}
		}

		records, err := repo.ListPersonalRecords(ctx, uid)
		if err != nil || len(records) != 2 {
			t.Fatalf("personal records: %+v (%v)", records, err)
		}
		for _, rec := range records {
			if rec.Metric == bucket.Metric && rec.AchievedValue != want {
				t.Fatalf("wrong personal VAM: %+v", rec)
			}
		}
		history, err := repo.ListBestEffortHistory(ctx, uid, "ride", "vam", "duration", 300)
		if err != nil || len(history) != 1 || history[0].AchievedValue != want {
			t.Fatalf("history: %+v (%v)", history, err)
		}
		board, err := repo.ListCommunityRecords(ctx, &bucket)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, rec := range board {
			if rec.MemberID == uid {
				found = true
				if rec.AchievedValue != want {
					t.Fatalf("wrong community VAM: %+v", rec)
				}
			}
		}
		if !found {
			t.Fatal("missing community VAM")
		}
		comparison, err := repo.ListComparisonRecords(ctx, uid, uid, opponent)
		if err != nil || len(comparison) != 2 {
			t.Fatalf("comparison records: %+v (%v)", comparison, err)
		}
		for _, rec := range comparison {
			if rec.Bucket == bucket && rec.Effort.Value != want {
				t.Fatalf("wrong comparison VAM: %+v", rec)
			}
		}
		report, err := NewActivityRepo(pool).OwnReport(ctx, uid, "records", port.SportsFilter{
			Sport: domain.ActivityTypeRide, Activity: &aid, Limit: 10,
		})
		if err != nil || len(report) != 2 {
			t.Fatalf("MCP records: %+v (%v)", report, err)
		}
		for _, rec := range report {
			if rec["metric"] == "vam" && rec["achieved_value"] != want {
				t.Fatalf("wrong MCP VAM: %+v", rec)
			}
		}
	}
	pin := func(source domain.SourceID) {
		t.Helper()
		if _, err := pool.Exec(ctx, `UPDATE activities SET merge_provenance = jsonb_build_object('elevation', $1::text)
			WHERE id=$2`, source.String(), aid.UUID()); err != nil {
			t.Fatal(err)
		}
	}

	// Changing the elevation winner changes every view without rebuilding
	// or deleting historical source efforts.
	pin(edge)
	assert(edge, 192)
	pin(watch)
	assert(watch, 780)
	if _, err := pool.Exec(ctx, `UPDATE activities SET merge_provenance='{}' WHERE id=$1`, aid.UUID()); err != nil {
		t.Fatal(err)
	}
	assert(watch, 780)
}
