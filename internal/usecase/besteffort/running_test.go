package besteffort

import (
	"math"
	"testing"
	"time"

	"github.com/opencairn-org/cairn-core/internal/domain"
)

func TestRunningDistanceEffortsReference(t *testing.T) {
	uc := NewComputeBestEffortsForSource(nil, nil, nil, nil, nil, nil)
	act := domain.Activity{Type: domain.ActivityTypeRun}
	src := domain.ActivitySource{}
	start := time.Unix(1000, 0).UTC()
	tests := []struct {
		name       string
		distance   int
		samples    int
		pauseAfter int
		wantTime   float64
	}{
		{"400 m with a 20 s pause", 400, 121, 50, 120},
		{"exact international mile", 1609, 405, -1, 1609.344 / 4},
		{"exact half marathon", 21097, 5276, -1, 21097.5 / 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			samples := make([]domain.StreamSample, tt.samples)
			for second := range samples {
				moving := second
				if tt.pauseAfter >= 0 && second > tt.pauseAfter {
					moving -= min(20, second-tt.pauseAfter)
				}
				samples[second] = domain.StreamSample{
					Timestamp: start.Add(time.Duration(second) * time.Second), DistanceM: new(float64(moving * 4)),
				}
			}
			window := windowSpec{domain.BestEffortMetricPace, domain.BestEffortWindowDistance, tt.distance}
			out := uc.computeAll(act, src, samples, []windowSpec{window})
			if len(out) != 1 || math.Abs(out[0].DurationS-tt.wantTime) > 1e-8 || out[0].DownhillExcluded {
				t.Fatalf("elapsed distance effort = %+v, want %.8f seconds", out, tt.wantTime)
			}
			if tt.pauseAfter > 0 {
				// A 400 m effort cannot jump across missing GPS time.
				for i := tt.pauseAfter; i < len(samples); i++ {
					samples[i].Timestamp = samples[i].Timestamp.Add(time.Minute)
				}
				if out := uc.computeAll(act, src, samples, []windowSpec{window}); len(out) != 0 {
					t.Fatalf("effort crossed a recording gap: %+v", out)
				}
			}
		})
	}
}
