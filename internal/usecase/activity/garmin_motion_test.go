package activity

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/opencairn-org/cairn-core/internal/domain"
)

func TestGarminMotionOverrides(t *testing.T) {
	owner := domain.UserID(uuid.New())
	edge := domain.ActivitySource{ID: domain.SourceID(uuid.New()), UserID: owner, Provider: "garmin", SourceWorkerName: "garmin-connect",
		ImportedAt: time.Unix(1, 0), Parsed: domain.ActivitySourcePayload{
			Type: domain.ActivityTypeRide, HasStream: true, StartTime: time.Unix(1, 0),
			ElapsedDuration: 50 * time.Minute, MovingDuration: 40 * time.Minute,
			Summary: domain.ActivitySummary{DistanceM: domain.Ptr(16000.0), ElevationGainM: domain.Ptr(60.0)},
		}}
	watch := edge
	watch.ID, watch.ImportedAt = domain.SourceID(uuid.New()), time.Unix(2, 0)
	watch.Parsed.Summary = domain.ActivitySummary{DistanceM: domain.Ptr(16150.0), ElevationGainM: domain.Ptr(150.0), AvgHeartRateBpm: domain.Ptr(140)}
	watch.Parsed.ElapsedDuration = 67 * time.Minute
	sources := []domain.ActivitySource{edge, watch}
	resolver := func(t domain.ActivityType) domain.MergePolicy { return domain.DefaultMergePolicyFor(t) }
	id := domain.ActivityID(uuid.New())
	initial, err := domain.Merge(id, sources, resolver, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	load := func(id domain.SourceID) ([]domain.StreamSample, error) {
		count := 100
		if id == edge.ID {
			count = 400
		}
		samples := make([]domain.StreamSample, count)
		for i := range samples {
			samples[i].Latitude, samples[i].Longitude = domain.Ptr(51.0), domain.Ptr(4.0)
		}
		return samples, nil
	}
	pins, err := garminMotionOverrides(load, initial, sources, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := domain.MergeWithOverrides(id, sources, resolver, pins, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got.PrimaryStreamSourceID == nil || *got.PrimaryStreamSourceID != edge.ID ||
		got.Summary.DistanceM == nil || *got.Summary.DistanceM != 16000 ||
		got.Summary.ElevationGainM == nil || *got.Summary.ElevationGainM != 60 ||
		got.Summary.AvgHeartRateBpm == nil || *got.Summary.AvgHeartRateBpm != 140 ||
		got.ElapsedDuration != edge.Parsed.ElapsedDuration {
		t.Fatalf("motion and heart rate not combined: %+v", got)
	}
	manual := map[domain.FieldGroup]domain.SourceID{domain.FieldGroupGPSTrack: watch.ID}
	if got, err := garminMotionOverrides(load, initial, sources, manual); err != nil || got != nil {
		t.Fatalf("manual track pin should win: %v %v", got, err)
	}
}
