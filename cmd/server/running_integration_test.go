//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/twpayne/go-polyline"

	"github.com/opencairn-org/cairn-core/internal/db"
	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/port"
	"github.com/opencairn-org/cairn-core/internal/usecase/activity"
	"github.com/opencairn-org/cairn-core/internal/usecase/gear"
	"github.com/opencairn-org/cairn-core/internal/usecase/segment"
)

func TestAPI_PelotonSportsRemainIsolated(t *testing.T) {
	env := newITestEnv(t)
	alex := env.user("alex", domain.UserRoleUser)
	sam := env.user("sam", domain.UserRoleAdmin)
	ctx := t.Context()
	base := time.Now().UTC().AddDate(0, 0, -5).Truncate(time.Hour)
	buildFixture := func(sport domain.ActivityType, gearKind domain.GearKind, secondsStep time.Duration) domain.RecordedRouteID {
		t.Helper()
		equipment, err := env.app.Gear.Create(ctx, alex.userID, gear.CreateInput{Kind: gearKind, Name: "Fixture " + string(gearKind)})
		if err != nil {
			t.Fatal(err)
		}
		if err := env.app.Gear.SetDefault(ctx, alex.userID, sport, equipment.ID); err != nil {
			t.Fatal(err)
		}
		scoped := port.WithSport(ctx, sport)
		first := importSportRecording(t, env, alex, sport, base, secondsStep)
		importSportRecording(t, env, alex, sport, base.AddDate(0, 0, 1), secondsStep)
		second := importSportRecording(t, env, sam, sport, base, secondsStep)
		checkSportStats(t, env, alex, scoped, first)
		checkSportSegment(t, env, alex, scoped, first, second)
		checkSportMap(t, env, alex, scoped, sport)
		g, err := env.app.Gear.Get(scoped, alex.userID, equipment.ID)
		if err != nil || g.ActivityCount != 2 || math.Abs(g.TotalDistanceM-2400) > 1e-5 {
			t.Fatalf("%s gear = %+v %v", sport, g, err)
		}
		return buildSportRoutes(t, env, alex, scoped)
	}
	cycling := buildFixture(domain.ActivityTypeRide, domain.GearKindBike, time.Second)
	running := buildFixture(domain.ActivityTypeRun, domain.GearKindShoe, 2*time.Second)
	if running == cycling {
		t.Fatal("identical geometry crossed the route sport boundary")
	}
	// Switch back after preparing warm running caches.
	checkSportMap(t, env, alex, port.WithSport(ctx, domain.ActivityTypeRide), domain.ActivityTypeRide)
	for _, tc := range []struct {
		sport domain.ActivityType
		own   domain.RecordedRouteID
		other domain.RecordedRouteID
	}{
		{domain.ActivityTypeRide, cycling, running},
		{domain.ActivityTypeRun, running, cycling},
	} {
		query := "?sport=" + string(tc.sport)
		alex.do(http.MethodGet, "/api/routes/"+tc.other.String()+query, nil, http.StatusNotFound)
		gpx := alex.do(http.MethodGet, "/api/routes/"+tc.own.String()+"/gpx"+query, nil, http.StatusOK)
		if !bytes.Contains(gpx, []byte("<trkpt")) {
			t.Fatalf("%s export contains no track", tc.sport)
		}
	}
}

func importSportRecording(t *testing.T, env *itestEnv, user *itestClient, sport domain.ActivityType, start time.Time, step time.Duration) activity.IngestResult {
	t.Helper()
	samples := make([]domain.StreamSample, 121)
	degrees := 180 / (math.Pi * 6371000 * math.Cos(47*math.Pi/180))
	for i := range samples {
		distance := 10 * float64(i)
		samples[i] = domain.StreamSample{Timestamp: start.Add(time.Duration(i) * step),
			Latitude: new(47.0), Longitude: new(8 + distance*degrees), DistanceM: &distance,
			HeartRateBpm: new(int16(150)), PowerW: new(int16(215))}
	}
	duration := 120 * step
	in := activity.IngestInput{UserID: user.userID, Provider: "upload", SourceWorkerName: "test",
		ExternalID: fmt.Sprintf("%s-%d", sport, start.Unix()), Stream: samples,
		Payload: domain.ActivitySourcePayload{Type: sport, HasStream: true,
			StartTime: start, EndTime: start.Add(duration), Timezone: "UTC",
			MovingDuration: duration, ElapsedDuration: duration,
			Summary: domain.ActivitySummary{DistanceM: new(1200.0), AvgPowerW: new(215), AvgHeartRateBpm: new(150)},
		},
	}
	out, err := env.app.Pipeline.IngestSource(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	again, err := env.app.Pipeline.IngestSource(t.Context(), in)
	if err != nil || again.ActivityID != out.ActivityID || again.SourceID != out.SourceID {
		t.Fatalf("repeat import did not retain %s identity: %+v %v", sport, again, err)
	}
	return again
}

func checkSportStats(t *testing.T, env *itestEnv, user *itestClient, ctx context.Context, first activity.IngestResult) {
	t.Helper()
	sport := port.Sport(ctx)
	query := "?sport=" + string(sport)
	var payload struct {
		Totals struct {
			Count    int
			Distance float64 `json:"distance_m"`
		}
	}
	body := user.do(http.MethodGet, "/api/overview"+query, nil, http.StatusOK)
	if err := json.Unmarshal(body, &payload); err != nil || payload.Totals.Count != 2 || math.Abs(payload.Totals.Distance-2400) > 1e-5 {
		t.Fatalf("%s overview %s, %v", sport, body, err)
	}
	records, err := env.app.BestEfforts.ListPersonalRecords(ctx, user.userID)
	if err != nil || len(records) == 0 {
		t.Fatalf("missing %s records: %v", sport, err)
	}
	for _, record := range records {
		if record.ActivityType != sport {
			t.Fatalf("%s scope returned %s record", sport, record.ActivityType)
		}
	}
	analysis, err := env.app.Stats.Analysis(ctx, user.userID, 20)
	if err != nil || len(analysis.Stress) != 2 {
		t.Fatalf("%s load history %+v %v", sport, analysis, err)
	}
	if sport == domain.ActivityTypeRun {
		stats, err := env.app.Stats.Get(ctx, user.userID)
		if err != nil || len(stats.RunningPeriods) < 3 {
			t.Fatalf("running periods %+v %v", stats.RunningPeriods, err)
		}
		for _, period := range stats.RunningPeriods {
			if period.AvgPaceS == nil || math.Abs(*period.AvgPaceS-200) > 1e-9 {
				t.Fatalf("unexpected running pace in %+v", period)
			}
		}

		if first.Activity.Summary.TSS == nil || *first.Activity.Summary.TSS != 4 || analysis.Coverage.DurationEstimate != 2 {
			t.Fatalf("running duration estimate %+v %+v", first.Activity.Summary, analysis.Coverage)
		}
	}
}

func checkSportSegment(t *testing.T, env *itestEnv, alex *itestClient, ctx context.Context, first, second activity.IngestResult) {
	t.Helper()
	sport := port.Sport(ctx)
	line := [][]float64{{47, 8.003}, {47, 8.010}}
	native, err := env.app.SegmentAuthoring.Create(ctx, alex.userID, domain.NativeSegmentInput{
		Name: "Fixture " + string(sport), ActivityType: sport,
		Scope: domain.SegmentScopeInstance, Polyline: string(polyline.EncodeCoords(line)),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range []domain.SourceID{first.SourceID, second.SourceID} {
		if _, err := env.app.MatchSegments.Execute(ctx, segment.Input{ActivitySourceID: src}); err != nil {
			t.Fatal(err)
		}
	}
	body := alex.do(http.MethodGet, "/api/head-to-head?second=sam&sport="+string(sport), nil, http.StatusOK)
	if !bytes.Contains(body, []byte(native.ID.String())) {
		t.Fatalf("%s segment missing in comparison: %s", sport, body)
	}
}

func checkSportMap(t *testing.T, env *itestEnv, user *itestClient, ctx context.Context, sport domain.ActivityType) {
	t.Helper()
	got := readPerformanceMap(t, user, "sport="+string(sport))
	if got.Matched != 2 || got.WithTrack != 2 || len(got.GeoJSON.Features) == 0 {
		t.Fatalf("%s heatmap mixed or missing tracks: %+v", sport, got)
	}
	for range 3 {
		snapshot, err := env.app.TerritoryMaps.Get(ctx, user.userID, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		if snapshot.Pending == 0 {
			if len(snapshot.GeoJSON.Features) == 0 {
				t.Fatalf("no %s Territory contributions", sport)
			}
			return
		}
	}
	t.Fatal("Territory cache did not finish")
}

func buildSportRoutes(t *testing.T, env *itestEnv, user *itestClient, ctx context.Context) domain.RecordedRouteID {
	t.Helper()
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
	if err != nil || len(list.Routes) != 1 || list.Routes[0].Rides != 3 {
		t.Fatalf("%s route did not cluster: %+v %v", port.Sport(ctx), list, err)
	}
	return list.Routes[0].ID
}

func TestAPI_PelotonPopulatedV1Upgrade(t *testing.T) {
	env := newITestEnv(t)
	ctx := t.Context()
	if _, err := db.MigrateDownTo(ctx, env.pool, 93); err != nil {
		t.Fatal(err)
	}
	user := env.user("preserved", domain.UserRoleUser)
	body := map[string]any{"type": "ride", "start_time": "2026-10-20T08:00:00Z",
		"title": "Before upgrade", "elapsed_duration_s": 3600, "moving_duration_s": 3500, "distance_m": 25000}
	saved := user.post("/api/activities/manual", body, http.StatusOK)
	before := user.do(http.MethodGet, "/api/overview?sport=ride", nil, http.StatusOK)
	if _, err := db.MigrateUp(ctx, env.pool); err != nil {
		t.Fatal(err)
	}
	after := user.do(http.MethodGet, "/api/overview?sport=ride", nil, http.StatusOK)
	if !bytes.Equal(before, after) || !bytes.Contains(after, []byte(fmt.Sprint(saved["activity_id"]))) {
		t.Fatalf("cycling overview changed across upgrade\nbefore %s\nafter %s", before, after)
	}
}

func TestAPI_ReclassifyingActivityRebuildsSportData(t *testing.T) {
	env := newITestEnv(t)
	user := env.user("sport-editor", domain.UserRoleUser)
	ctx := t.Context()
	bike, err := env.app.Gear.Create(ctx, user.userID, gear.CreateInput{Kind: domain.GearKindBike, Name: "Touring bike"})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.app.Gear.SetDefault(ctx, user.userID, domain.ActivityTypeRide, bike.ID); err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC().AddDate(0, 0, -1).Truncate(time.Hour)
	recording := importSportRecording(t, env, user, domain.ActivityTypeRide, start, 2*time.Second)
	if got := readPerformanceMap(t, user, "sport=ride"); got.Matched != 1 || got.WithTrack != 1 {
		t.Fatalf("ride cache was not prepared: %+v", got)
	}
	run := domain.ActivityTypeRun
	updated, err := env.app.ActivityEditor.Update(ctx, user.userID, recording.ActivityID, domain.ActivityPatch{
		Overlay: domain.OverlayPatch{Type: &domain.Clearable[domain.ActivityType]{Value: &run}},
	})
	if err != nil || updated.Type != run || updated.ID != recording.ActivityID {
		t.Fatalf("classification edit %+v %v", updated, err)
	}
	if got := readPerformanceMap(t, user, "sport=ride"); got.Matched != 0 {
		t.Fatalf("old sport returned a cached activity: %+v", got)
	}
	if got := readPerformanceMap(t, user, "sport=run"); got.Matched != 1 || got.WithTrack != 1 {
		t.Fatalf("new sport did not rebuild the track: %+v", got)
	}
	g, err := env.app.Gear.Get(ctx, user.userID, bike.ID)
	if err != nil || g.ActivityCount != 0 || g.TotalDistanceM != 0 {
		t.Fatalf("bike retained running mileage: %+v %v", g, err)
	}
	cycling, err := env.app.BestEfforts.ListPersonalRecords(port.WithSport(ctx, domain.ActivityTypeRide), user.userID)
	if err != nil || len(cycling) != 0 {
		t.Fatalf("cycling has stale records: %+v %v", cycling, err)
	}
	running, err := env.app.BestEfforts.ListPersonalRecords(port.WithSport(ctx, run), user.userID)
	if err != nil || len(running) == 0 || running[0].ActivityID != recording.ActivityID {
		t.Fatalf("running records were not rebuilt: %+v %v", running, err)
	}
}
