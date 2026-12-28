package view

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/domain/streamalign"
)

func TestGarminMergedStreamMotionAndHeartRate(t *testing.T) {
	edgeID, watchID := domain.SourceID(uuid.New()), domain.SourceID(uuid.New())
	start := time.Unix(1000, 0)
	edge := domain.Stream{ActivitySourceID: edgeID}
	watch := domain.Stream{ActivitySourceID: watchID}
	for i := 0; i <= 20; i++ {
		at := start.Add(time.Duration(i) * time.Second)
		watch.Samples = append(watch.Samples, domain.StreamSample{Timestamp: at, HeartRateBpm: domain.Ptr(int16(140)), Latitude: domain.Ptr(52.0), Longitude: domain.Ptr(4.0)})
		if i <= 10 {
			edge.Samples = append(edge.Samples, domain.StreamSample{Timestamp: at, Latitude: domain.Ptr(51.0), Longitude: domain.Ptr(4.0)})
		}
	}
	streams := map[domain.SourceID]domain.Stream{edgeID: edge, watchID: watch}
	sources := []domain.ActivitySource{
		{ID: edgeID, Provider: "garmin", SourceWorkerName: "garmin-connect"},
		{ID: watchID, Provider: "garmin", SourceWorkerName: "garmin-connect"},
	}
	primary, ok := garminPrimaryStream(domain.Activity{Type: domain.ActivityTypeRide, PrimaryStreamSourceID: &edgeID}, sources, streams)
	if !ok {
		t.Fatal("expected a combined Garmin ride")
	}
	winners := streamalign.PreferredWinners(streams, streams)
	preferGarminMotion(winners, primary, streams)
	merged := streamalign.Build(streams, winners, streamalign.Options{})
	trimGarminGrid(&merged, primary)
	if merged.Provenance[domain.StreamChannelLatitude] != edgeID ||
		merged.Provenance[domain.StreamChannelHeartRate] != watchID ||
		len(merged.Grid) != 11 || !merged.Grid[len(merged.Grid)-1].Equal(start.Add(10*time.Second)) {
		t.Fatalf("wrong merged stream: %+v", merged)
	}
}
