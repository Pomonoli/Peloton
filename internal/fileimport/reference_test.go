package fileimport

import (
	"testing"
	"time"

	"github.com/opencairn-org/cairn-core/internal/protoconv"
)

func TestReferenceIrregularTCX(t *testing.T) {
	// Two covered intervals: 2 s from 100 to 160 W, then 8 s from
	// 160 to 0 W. Integral = 2*130 + 8*80 = 900 J over 10 s.
	// The final point is separated by a 60 s outage and has no power.
	const recording = `<TrainingCenterDatabase><Activities><Activity Sport="Biking"><Lap><Track>
<Trackpoint><Time>2026-03-29T00:59:54Z</Time><AltitudeMeters>0</AltitudeMeters><Cadence>60</Cadence><HeartRateBpm><Value>100</Value></HeartRateBpm><Extensions><TPX><Watts>100</Watts></TPX></Extensions></Trackpoint>
<Trackpoint><Time>2026-03-29T00:59:56Z</Time><AltitudeMeters>8</AltitudeMeters><Cadence>80</Cadence><HeartRateBpm><Value>140</Value></HeartRateBpm><Extensions><TPX><Watts>160</Watts></TPX></Extensions></Trackpoint>
<Trackpoint><Time>2026-03-29T01:00:04Z</Time><AltitudeMeters>4</AltitudeMeters><Cadence>0</Cadence><HeartRateBpm><Value>140</Value></HeartRateBpm><Extensions><TPX><Watts>0</Watts></TPX></Extensions></Trackpoint>
<Trackpoint><Time>2026-03-29T01:01:04Z</Time><AltitudeMeters>70</AltitudeMeters></Trackpoint>
</Track></Lap></Activity></Activities></TrainingCenterDatabase>`
	p, st, err := Parse("reference.tcx", []byte(recording))
	if err != nil {
		t.Fatal(err)
	}
	s := p.Summary
	if s.AvgPowerW == nil || *s.AvgPowerW != 90 || s.GetMaxPowerW() != 160 ||
		s.GetAvgHeartRateBpm() != 136 || s.GetMaxHeartRateBpm() != 140 ||
		s.GetAvgCadence() != 46 || s.GetMaxCadence() != 80 {
		t.Errorf("want 90/160 W, 136/140 bpm, 46/80 rpm, got %v", s)
	}
	if s.MinElevationM == nil || *s.MinElevationM != 0 || s.GetMaxElevationM() != 70 ||
		s.GetElevationGainM() != 8 || s.GetElevationLossM() != 4 {
		t.Errorf("want 0–70 m elevation, 8 m ascent and 4 m descent, got %v", s)
	}
	samples := protoconv.ActivityStreamSamplesFromProto(st, p.StartTime.AsTime())
	if samples[2].PowerW == nil || *samples[2].PowerW != 0 || samples[3].PowerW != nil ||
		samples[2].Cadence == nil || *samples[2].Cadence != 0 || samples[3].Cadence != nil {
		t.Error("recorded zero and missing sensor values must remain distinct")
	}
}

func TestReferenceElevationNoise(t *testing.T) {
	start := time.Unix(1700000000, 0)
	builder := newActivityBuilder("Elevation trace", "cycling")
	for i, height := range []float64{0, 1, 0, 1, 0, 10, 8, 11, 7, 8, 7} {
		builder.add(samplePoint{Time: start.Add(time.Duration(i*2) * time.Second), Alt: &height})
	}
	p, _, err := builder.finish()
	if err != nil {
		t.Fatal(err)
	}
	if p.Summary.GetElevationGainM() != 11 || p.Summary.GetElevationLossM() != 4 {
		t.Fatalf("want one 11 m climb and one 4 m descent, got %v", p.Summary)
	}
}
