//go:build integration

package main

import (
	"bytes"
	"fmt"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/twpayne/go-polyline"

	"github.com/opencairn-org/cairn-core/internal/adapter/secondary/postgres"
	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/port"
	"github.com/opencairn-org/cairn-core/internal/usecase/activity"
	"github.com/opencairn-org/cairn-core/internal/usecase/gear"
	"github.com/opencairn-org/cairn-core/internal/usecase/pipeline"
)

func TestAPI_BorrowedRecordingsStayOutOfCompetition(t *testing.T) {
	env := newITestEnv(t)
	owner := env.user("record-owner", domain.UserRoleUser)
	viewer := env.user("record-viewer", domain.UserRoleUser)
	ctx := t.Context()
	start := time.Date(2026, 10, 5, 10, 0, 0, 0, time.UTC)
	ride := importSportRecording(t, env, owner, domain.ActivityTypeRide, start, time.Second)
	for _, sport := range []domain.ActivityType{domain.ActivityTypeRide, domain.ActivityTypeRun} {
		t.Run(string(sport), func(t *testing.T) {
			scoped := port.WithSport(ctx, sport)
			native, err := env.app.SegmentAuthoring.Create(scoped, owner.userID, domain.NativeSegmentInput{
				Name: "Measured path", ActivityType: sport, Scope: domain.SegmentScopeInstance,
				Polyline: string(polyline.EncodeCoords([][]float64{{47, 8.003}, {47, 8.010}})),
			})
			if err != nil {
				t.Fatal(err)
			}
			measured := importSportRecording(t, env, owner, sport, start.AddDate(0, 0, 1), time.Second)
			// A copied primary route must not disqualify a measured source
			// that already belongs to this same activity.
			if _, err := env.app.Pipeline.BorrowFrom(scoped, pipeline.BorrowInput{
				UserID: owner.userID, DonorID: ride.ActivityID, TargetID: measured.ActivityID,
				Groups: []domain.FieldGroup{domain.FieldGroupGPSTrack},
			}); err != nil {
				t.Fatal(err)
			}
			other := importSportRecording(t, env, viewer, sport, start.AddDate(0, 0, 1), 2*time.Second)
			target := manualFixture(t, env, owner, sport, start.AddDate(0, 0, 3), new(1200.0), 2*time.Minute, 2*time.Minute)
			copied, err := env.app.Pipeline.BorrowFrom(scoped, pipeline.BorrowInput{
				UserID: owner.userID, DonorID: ride.ActivityID, TargetID: target.ActivityID,
				Groups: []domain.FieldGroup{domain.FieldGroupGPSTrack},
			})
			if err != nil {
				t.Fatal(err)
			}
			var rows int
			for _, table := range []string{"best_efforts", "segment_efforts"} {
				if err := env.pool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE activity_source_id = $1", copied.UUID()).Scan(&rows); err != nil || rows != 0 {
					t.Fatalf("%s contains %d copied efforts: %v", table, rows, err)
				}
			}
			// Simulate previously written efforts. They would beat the measured
			// recordings if any ranking admitted the copied source.
			bucket := domain.RecordBucket{ActivityType: sport, Metric: domain.BestEffortMetricPace, WindowKind: domain.BestEffortWindowDistance, WindowValue: 1000}
			err = env.app.BestEfforts.SaveEfforts(ctx, []domain.BestEffort{{
				ID: domain.BestEffortID(uuid.New()), ActivityID: target.ActivityID, ActivitySourceID: copied, UserID: owner.userID,
				ActivityType: sport, Metric: bucket.Metric, WindowKind: bucket.WindowKind, WindowValue: bucket.WindowValue,
				AchievedValue: 85, Timestamp: start, CreatedAt: start, DurationS: 85, DistanceM: new(1000.0),
			}})
			if err != nil {
				t.Fatal(err)
			}
			segments := postgres.NewSegmentRepo(env.pool)
			if err := segments.SaveSegmentEffort(ctx, domain.SegmentEffort{
				ID: domain.SegmentEffortID(uuid.New()), SegmentID: native.ID, ActivityID: target.ActivityID, ActivitySourceID: copied,
				UserID: owner.userID, ElapsedS: 10, MovingS: 10, StartTime: start, CreatedAt: start, EndOffset: 1,
			}); err != nil {
				t.Fatal(err)
			}
			winner := measured.ActivityID
			if sport == domain.ActivityTypeRide {
				winner = ride.ActivityID // tied, but recorded a day earlier
			}
			records, err := env.app.BestEfforts.ListCommunityRecords(scoped, &bucket)
			if err != nil || len(records) != 2 || records[0].ActivityID != winner || records[1].ActivityID != other.ActivityID {
				t.Fatalf("community records: %+v (%v)", records, err)
			}
			query := "?sport=" + string(sport)
			for _, path := range []string{
				"/api/segments/" + native.ID.String() + "/leaderboard" + query,
				"/api/head-to-head" + query + "&first=record-owner&second=record-viewer",
			} {
				body := viewer.do(http.MethodGet, path, nil, http.StatusOK)
				if bytes.Contains(body, []byte(target.ActivityID.String())) || !bytes.Contains(body, []byte(measured.ActivityID.String())) {
					t.Fatalf("%s returned wrong attempts: %s", path, body)
				}
			}
			var catalog struct {
				Segments []struct {
					ID   string
					Time float64 `json:"best_elapsed_s"`
				}
			}
			routeJSON(t, owner, "/api/segments"+query, &catalog)
			if len(catalog.Segments) != 1 || catalog.Segments[0].ID != native.ID.String() || catalog.Segments[0].Time <= 10 {
				t.Fatalf("Local KOM used a copied result or lost the measured attempts: %+v", catalog)
			}
			act, err := postgres.NewActivityRepo(env.pool).GetActivity(ctx, target.ActivityID)
			if err != nil || act.PrimaryStreamSourceID == nil || *act.PrimaryStreamSourceID != copied {
				t.Fatalf("borrowed track is unavailable: %+v (%v)", act.PrimaryStreamSourceID, err)
			}
		})
	}
}

func manualFixture(t *testing.T, env *itestEnv, user *itestClient, sport domain.ActivityType, start time.Time, distance *float64, moving, elapsed time.Duration) activity.IngestResult {
	t.Helper()
	result, err := env.app.IngestActivity.Execute(t.Context(), activity.IngestInput{
		UserID: user.userID, Provider: "manual", SourceWorkerName: "test",
		ExternalID: fmt.Sprintf("%s-%d", sport, start.Unix()),
		Payload: domain.ActivitySourcePayload{
			Type: sport, StartTime: start, EndTime: start.Add(elapsed), Timezone: "UTC",
			MovingDuration: moving, ElapsedDuration: elapsed, Summary: domain.ActivitySummary{DistanceM: distance},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestAPI_RunningPaceEligibility(t *testing.T) {
	env := newITestEnv(t)
	user := env.user("pace-fixture", domain.UserRoleUser)
	ctx := port.WithSport(t.Context(), domain.ActivityTypeRun)
	start := time.Date(2026, 10, 5, 10, 0, 0, 0, time.UTC)
	first := manualFixture(t, env, user, domain.ActivityTypeRun, start, new(5000.0), 25*time.Minute, 25*time.Minute)
	second := manualFixture(t, env, user, domain.ActivityTypeRun, start.Add(time.Hour), new(10000.0), time.Hour, time.Hour)
	for i, fixture := range []struct {
		distance *float64
		moving   time.Duration
	}{
		{new(0.0), 10 * time.Minute}, {nil, 10 * time.Minute},
		{new(5000.0), 0}, {new(5000.0), 10 * time.Second}, {new(200.0), 10 * time.Minute},
	} {
		a := manualFixture(t, env, user, domain.ActivityTypeRun, start.Add(time.Duration(2+i)*2*time.Hour), fixture.distance, min(fixture.moving, 5*time.Minute), 5*time.Minute)
		// Exercise stored duration values even when normal ingestion has
		// normalized the supplied duration using the source's elapsed time.
		_, err := env.pool.Exec(ctx, "UPDATE activities SET moving_duration_s = $2 WHERE id = $1", a.ActivityID.UUID(), int64(fixture.moving.Seconds()))
		if err != nil {
			t.Fatal(err)
		}
	}
	repo := postgres.NewActivityRepo(env.pool)
	totals, err := repo.ActivitySportTotals(ctx, user.userID, port.ActivityListFilter{})
	if err != nil || len(totals) != 1 || totals[0].Count != 7 || totals[0].DistanceM != 25200 || totals[0].MovingS != 6910 ||
		totals[0].SpeedKmh == nil || math.Abs(3600 / *totals[0].SpeedKmh - 340) > 1e-9 {
		t.Fatalf("expected 5:40/km with all activities retained: %+v (%v)", totals, err)
	}
	trends, err := repo.RunningTrends(ctx, user.userID, port.ActivityListFilter{})
	if err != nil || len(trends) != 3 {
		t.Fatalf("running periods: %+v (%v)", trends, err)
	}
	for _, period := range trends {
		if period.Count != 7 || period.DistanceM != 25200 || period.AvgPaceS == nil || math.Abs(*period.AvgPaceS-340) > 1e-9 {
			t.Fatalf("running trend: %+v", period)
		}
	}
	feed, matched, err := repo.ListActivitiesFiltered(ctx, user.userID, port.ActivityListFilter{Sort: "speed_desc"})
	if err != nil || matched != 7 || len(feed) != 7 || feed[0].ID != first.ActivityID || feed[1].ID != second.ActivityID {
		t.Fatalf("running feed = %d, %+v (%v)", matched, feed, err)
	}
	for _, act := range feed[2:] {
		if act.Summary.AvgSpeedMps != nil {
			t.Fatalf("invalid activity displayed a pace: %+v", act)
		}
	}
	points, err := repo.ListSpeedDistance(ctx, user.userID, port.ActivityListFilter{})
	if err != nil || len(points) != 2 || points[0].ID != first.ActivityID || points[1].ID != second.ActivityID {
		t.Fatalf("running scatter: %+v (%v)", points, err)
	}

	validRoute := importSportRecording(t, env, user, domain.ActivityTypeRun, start.AddDate(0, 0, 1), 2*time.Second)
	invalidRoute := importSportRecording(t, env, user, domain.ActivityTypeRun, start.AddDate(0, 0, 2), 2*time.Second)
	if _, err := env.pool.Exec(ctx, "UPDATE activities SET moving_duration_s = 12 WHERE id = $1", invalidRoute.ActivityID.UUID()); err != nil {
		t.Fatal(err)
	}
	for range 12 {
		worked, err := env.app.RouteProcessor.ProcessOne(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			break
		}
	}
	list, err := env.app.RecordedRoutes.List(ctx, user.userID, port.RecordedRouteQuery{Limit: 10})
	if err != nil || len(list.Routes) != 1 || list.Routes[0].Rides != 2 ||
		list.Routes[0].BestSpeedKmh == nil || math.Abs(*list.Routes[0].BestSpeedKmh-18) > 1e-6 {
		t.Fatalf("favorite routes should rank only valid pace and retain both completions: %+v (%v)", list, err)
	}
	var result struct {
		Recent []struct {
			ID    string
			Speed *float64 `json:"speed_kmh"`
		}
	}
	routeJSON(t, user, "/api/routes/"+list.Routes[0].ID.String()+"?sport=run", &result)
	if len(result.Recent) != 2 || result.Recent[0].ID != invalidRoute.ActivityID.String() || result.Recent[0].Speed != nil ||
		result.Recent[1].ID != validRoute.ActivityID.String() || result.Recent[1].Speed == nil {
		t.Fatalf("route detail pace: %+v", result)
	}
}

func TestAPI_DuplicateQueueSiblingChangesAfterMerge(t *testing.T) {
	env := newITestEnv(t)
	user := env.user("duplicate-reviewer", domain.UserRoleUser)
	start := time.Date(2026, 10, 5, 10, 0, 0, 0, time.UTC)
	first := manualFixture(t, env, user, domain.ActivityTypeRide, start, new(40000.0), time.Hour, time.Hour)
	second := manualFixture(t, env, user, domain.ActivityTypeRide, start.Add(time.Second), new(40001.0), time.Hour, time.Hour)
	third := manualFixture(t, env, user, domain.ActivityTypeRide, start.Add(2*time.Second), new(40002.0), time.Hour, time.Hour)
	repo := postgres.NewActivityRepo(env.pool)
	for _, pair := range [][2]domain.SourceID{{first.SourceID, second.SourceID}, {second.SourceID, third.SourceID}} {
		if err := repo.AddMatchConstraint(t.Context(), domain.MatchConstraint{
			UserID: user.userID, SourceA: pair[0], SourceB: pair[1], Kind: domain.ConstraintSuspectedDuplicate, Reason: "review fixture",
		}); err != nil {
			t.Fatal(err)
		}
	}
	type item struct {
		ID          string
		DuplicateOf string `json:"duplicate_of"`
	}
	read := func() []item {
		var queue struct{ Items []item }
		routeJSON(t, user, "/api/review-queue?sport=ride", &queue)
		return queue.Items
	}
	old := read()
	if len(old) != 2 {
		t.Fatalf("need two related suggestions: %+v", old)
	}
	user.post("/api/activities/merge", map[string]any{"activity_a": first.ActivityID.String(), "activity_b": second.ActivityID.String()})
	fresh := read()
	if len(fresh) != 1 || fresh[0].ID != third.ActivityID.String() || fresh[0].DuplicateOf != first.ActivityID.String() {
		t.Fatalf("the remaining suggestion should target the surviving activity: before %+v, after %+v", old, fresh)
	}
	user.do(http.MethodPost, "/api/activities/"+third.ActivityID.String()+"/reviewed", map[string]any{"duplicate_of": second.ActivityID.String()}, http.StatusNotFound)
}

func TestAPI_ActivityAndHeatmapFilterBoundaries(t *testing.T) {
	env := newITestEnv(t)
	user := env.user("calendar-bounds", domain.UserRoleUser)
	boundary := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	for _, sport := range []domain.ActivityType{domain.ActivityTypeRide, domain.ActivityTypeRun} {
		manualFixture(t, env, user, sport, boundary.Add(-time.Second), new(5000.0), time.Hour, time.Hour)
		midnight := manualFixture(t, env, user, sport, boundary, new(0.0), time.Hour, time.Hour)
		manualFixture(t, env, user, sport, boundary.Add(23*time.Hour), nil, time.Hour, time.Hour)
		manualFixture(t, env, user, sport, boundary.AddDate(0, 0, 1), new(7000.0), time.Hour, time.Hour)
		for _, tc := range []struct {
			query string
			want  int
		}{
			{"&from=2026-12-31&to=2027-01-01", 2},
			{"&from=2026-12-31&to=2027-01-02", 3},
			{"&from=2026-12-31T00:00:00Z&to=2027-01-01T00:00:00Z&distance_max_m=0", 1},
			{"&from=2026-12-31&to=2027-01-01&distance_min_m=0", 1},
			{"&from=2026-12-31&to=2027-01-01&distance_min_m=&distance_max_m=", 2},
		} {
			for _, endpoint := range []string{"/api/activities/feed", "/api/activities/heatmap/performance"} {
				path := endpoint + "?sport=" + string(sport) + tc.query
				var result struct {
					Matched    int
					Activities []struct{ ID string }
				}
				routeJSON(t, user, path, &result)
				if result.Matched != tc.want {
					t.Fatalf("%s: got %d matched activities, want %d", path, result.Matched, tc.want)
				}
				if endpoint == "/api/activities/feed" && tc.want == 1 &&
					(len(result.Activities) != 1 || result.Activities[0].ID != midnight.ActivityID.String()) {
					t.Fatalf("%s should match the midnight activity with zero distance: %+v", path, result)
				}
			}
		}
	}
}

func TestAPI_CreateAndReclassifyWithCompatibleGear(t *testing.T) {
	env := newITestEnv(t)
	user := env.user("equipment-editor", domain.UserRoleUser)
	ctx := t.Context()
	bike, err := env.app.Gear.Create(ctx, user.userID, gear.CreateInput{Kind: domain.GearKindBike, Name: "Road bike"})
	if err != nil {
		t.Fatal(err)
	}
	shoe, err := env.app.Gear.Create(ctx, user.userID, gear.CreateInput{Kind: domain.GearKindShoe, Name: "Running shoes"})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.app.Gear.SetDefault(ctx, user.userID, domain.ActivityTypeRide, bike.ID); err != nil {
		t.Fatal(err)
	}
	if err := env.app.Gear.SetDefault(ctx, user.userID, domain.ActivityTypeRun, shoe.ID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		initial     domain.ActivityType
		first, last domain.GearID
		next        domain.ActivityType
		enum        string
		start       string
	}{
		{domain.ActivityTypeRide, bike.ID, shoe.ID, domain.ActivityTypeRun, "ACTIVITY_TYPE_RUN", "2026-10-06T12:00:00Z"},
		{domain.ActivityTypeRun, shoe.ID, bike.ID, domain.ActivityTypeRide, "ACTIVITY_TYPE_RIDE", "2026-10-07T12:00:00Z"},
	} {
		data := map[string]any{
			"type": string(tc.initial), "start_time": tc.start, "elapsed_duration_s": 1800,
			"title": "Equipment fixture", "gear_id": tc.last.String(),
		}
		user.do(http.MethodPost, "/api/activities/manual", data, http.StatusBadRequest)
		data["gear_id"] = tc.first.String()
		out := user.post("/api/activities/manual", data)
		id := out["activity_id"].(string)
		update := map[string]any{
			"id": id, "fieldMask": []string{"type", "gear_id"}, "type": tc.enum, "gearId": tc.first.String(),
		}
		user.rpc("/cairn.v1.ActivityService/UpdateActivity", update, http.StatusNotFound)
		update["gearId"] = tc.last.String()
		user.rpc("/cairn.v1.ActivityService/UpdateActivity", update, http.StatusOK)
		activityID, err := domain.ParseUUID[domain.ActivityID](id)
		if err != nil {
			t.Fatal(err)
		}
		act, err := postgres.NewActivityRepo(env.pool).GetActivity(ctx, activityID)
		if err != nil || act.Type != tc.next || act.GearID == nil || *act.GearID != tc.last {
			t.Fatalf("reclassified activity: type %s, gear %v (%v)", act.Type, act.GearID, err)
		}
		initialEnum := "ACTIVITY_TYPE_RIDE"
		if tc.initial == domain.ActivityTypeRun {
			initialEnum = "ACTIVITY_TYPE_RUN"
		}
		user.rpc("/cairn.v1.ActivityService/UpdateActivity", map[string]any{
			"id": id, "fieldMask": []string{"type", "reset_gear"}, "type": initialEnum,
		}, http.StatusOK)
		act, err = postgres.NewActivityRepo(env.pool).GetActivity(ctx, activityID)
		if err != nil || act.Type != tc.initial || act.GearID == nil || *act.GearID != tc.first || act.GearSetBy != domain.GearSetByMerge {
			t.Fatalf("reset to reclassified sport's default: type %s, gear %v (%v)", act.Type, act.GearID, err)
		}
	}
}
