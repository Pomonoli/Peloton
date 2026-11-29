//go:build integration

package main

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/opencairn-org/cairn-core/internal/adapter/secondary/postgres"
	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/port"
)

func TestAPI_ReferenceTrainingHistoryAndVisibility(t *testing.T) {
	env := newITestEnv(t)
	ctx := t.Context()
	rider := env.user("reference-training", domain.UserRoleUser)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	first := today.AddDate(0, 0, -3).Add(time.Hour)
	ride := ingestStress(t, env, stressInput(rider.userID, "garmin", "reference-ride", first, time.Hour,
		domain.ActivitySummary{TSS: new(42.0)}))
	run := stressInput(rider.userID, "manual", "reference-run", first.AddDate(0, 0, 1), time.Hour, domain.ActivitySummary{})
	run.Payload.Type = domain.ActivityTypeRun
	noncycling := ingestStress(t, env, run)
	if noncycling.Activity.Summary.TSS != nil {
		t.Fatal("non-cycling activity was assigned a cycling training score")
	}

	// Simulate a prior-release score on an unsupported activity. The source
	// is kept and only cycling scores contribute to the daily curve.
	if _, err := env.pool.Exec(ctx, "UPDATE activities SET tss = 1000 WHERE id = $1", noncycling.ActivityID.UUID()); err != nil {
		t.Fatal(err)
	}
	ingestStress(t, env, stressInput(rider.userID, "garmin", "reference-zero", today.Add(-time.Hour), time.Hour,
		domain.ActivitySummary{TSS: new(0.0)}))
	got, err := env.app.Stats.Analysis(ctx, rider.userID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Load) != 4 || got.Coverage.Imported != 2 || len(got.Stress) != 2 {
		t.Fatalf("want four UTC days and two imported cycling scores, got %+v", got)
	}
	// Closed form for a single impulse of 42, with subsequent rest:
	// CTL(d)=(41/42)^d and ATL(d)=6(6/7)^d.
	for i, d := range got.Load {
		ctl := math.Pow(41.0/42, float64(i))
		atl := 6 * math.Pow(6.0/7, float64(i))
		round := func(v float64) float64 { return math.Round(v*10) / 10 }
		if d.CTL != round(ctl) || d.ATL != round(atl) || d.TSB != round(ctl-atl) || d.HasTSS != (i == 0 || i == 2) {
			t.Errorf("day %d: %+v", i, d)
		}
	}

	legacy, err := env.app.Stats.TrainingLoad(ctx, rider.userID, 10)
	if err != nil || !slices.Equal(legacy, got.Load) {
		t.Fatalf("training-load endpoint disagrees with Analysis: %+v, %v", legacy, err)
	}

	if err := env.app.Moderation.SetActivityHidden(ctx, ride.ActivityID, true); err != nil {
		t.Fatal(err)
	}
	shared, err := env.app.Stats.Analysis(port.WithActivityReadViewer(ctx, false), rider.userID, 10)
	if err != nil || len(shared.Load) != 2 || shared.Load[0].TSS != 0 || !shared.Load[0].HasTSS || shared.Load[1].ATL != 0 {
		t.Fatalf("hidden ride affected shared load: %+v, %v", shared, err)
	}
}

func TestAPI_ReferenceUTCYearAndWeightedCyclingSpeed(t *testing.T) {
	env := newITestEnv(t)
	rider := env.user("reference-calendar", domain.UserRoleUser)
	start := time.Date(2025, 12, 31, 23, 30, 0, 0, time.UTC)
	for i, ride := range []struct {
		start  time.Time
		moving time.Duration
		dist   *float64
	}{
		{start, 30 * time.Minute, new(18_000.0)},
		{start.Add(time.Hour), time.Hour, new(36_000.0)},
		{start.Add(2 * time.Hour), 30 * time.Minute, new(0.0)},
		{start.Add(3 * time.Hour), time.Hour, nil},
	} {
		in := stressInput(rider.userID, "manual", ride.start.String(), ride.start, ride.moving, domain.ActivitySummary{DistanceM: ride.dist})
		result := ingestStress(t, env, in)
		if i == 2 {
			assertTrainingValue(t, result.Activity.Summary.AvgSpeedMps, 0)
		}
	}

	// Force the session calendar away from UTC. The first ride starts at
	// 00:30 in Brussels and ends on January 1 in UTC.
	config := env.pool.Config()
	config.ConnConfig.RuntimeParams["timezone"] = "Europe/Brussels"
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := postgres.NewActivityRepo(pool)
	totals, err := repo.ActivitySportTotals(t.Context(), rider.userID, port.ActivityListFilter{})
	if err != nil || len(totals) != 1 || totals[0].Count != 4 || totals[0].DistanceM != 54_000 || totals[0].MovingS != 10_800 {
		t.Fatalf("cycling totals = %+v, %v", totals, err)
	}
	// 54 km over 2 hours of paired data, including known zero distance.
	assertTrainingValue(t, totals[0].SpeedKmh, 27)
	years, err := repo.ActivityYearStats(t.Context(), rider.userID)
	if err != nil || len(years) != 2 || years[0].Year != 2026 || years[0].Count != 3 ||
		years[1].Year != 2025 || years[1].Count != 1 || years[1].DistanceM != 18_000 {
		t.Fatalf("year totals = %+v, %v", years, err)
	}
	points, err := repo.ListSpeedDistance(t.Context(), rider.userID, port.ActivityListFilter{Year: 2025})
	if err != nil || len(points) != 1 || points[0].SpeedMps != 10 {
		t.Fatalf("2025 Speed vs Distance = %+v, %v", points, err)
	}
	points, err = repo.ListSpeedDistance(t.Context(), rider.userID, port.ActivityListFilter{Year: 2025, From: start.Add(time.Hour)})
	if err != nil || len(points) != 0 {
		t.Fatalf("year/date intersection = %+v, %v", points, err)
	}
}

func TestAPI_ReferenceReimportPreservesOriginalAndClearsStream(t *testing.T) {
	env := newITestEnv(t)
	ctx := t.Context()
	rider := env.user("reference-reimport", domain.UserRoleUser)
	start := time.Date(2025, 4, 4, 12, 0, 0, 0, time.UTC)
	in := stressInput(rider.userID, "upload", "reimport", start, time.Hour, domain.ActivitySummary{DistanceM: new(36.0)})
	in.RawBlobID, in.RawContentType, in.RawSizeBytes = "fixture-original", "application/gpx+xml", 128
	for i := range 7 {
		in.Stream = append(in.Stream, domain.StreamSample{
			Timestamp: start.Add(time.Duration(i) * time.Second),
			Latitude:  new(51 + float64(i)*0.000054), Longitude: new(4.0),
		})
	}
	first := ingestStress(t, env, in)
	if err := env.app.Streams.RefreshAggregates(ctx, first.SourceID); err != nil {
		t.Fatal(err)
	}
	query := domain.StreamQuery{ActivitySourceID: first.SourceID, Resolution: domain.StreamResolution5s}
	before, err := env.app.Streams.QueryStream(ctx, query)
	if err != nil || len(before.Samples) != 2 {
		t.Fatalf("expected two materialized buckets, got %+v, %v", before.Samples, err)
	}
	in.RawBlobID, in.RawContentType, in.RawSizeBytes = "", "", 0
	in.Stream = nil
	retry := ingestStress(t, env, in)
	if retry.SourceID != first.SourceID || retry.ActivityID != first.ActivityID || retry.Activity.PrimaryStreamSourceID == nil {
		t.Fatalf("summary-only retry changed identity or removed GPS: %+v", retry)
	}

	in.Stream = []domain.StreamSample{}
	replaced := ingestStress(t, env, in)
	source, err := env.app.Activities.GetSource(ctx, replaced.SourceID)
	if err != nil || source.RawBlobID != "fixture-original" || source.RawSizeBytes != 128 ||
		source.RawContentType != "application/gpx+xml" || source.Parsed.HasStream ||
		source.StartLat != nil || source.StartLng != nil || replaced.Activity.PrimaryStreamSourceID != nil {
		t.Fatalf("replacement archive or stream provenance = %+v, %v", source, err)
	}
	if err := env.app.Streams.RefreshAggregates(ctx, first.SourceID); err != nil {
		t.Fatal(err)
	}
	after, err := env.app.Streams.QueryStream(ctx, query)
	if err != nil || len(after.Samples) != 0 {
		t.Fatalf("cleared stream has cached samples: %+v, %v", after.Samples, err)
	}
}
