package domain

import (
	"testing"
	"time"
)

func TestRunningLoadReference(t *testing.T) {
	summary := ActivitySummary{AvgHeartRateBpm: new(135), DistanceM: new(6000.0), AvgPowerW: new(260)}
	// 30 minutes at 135/180 = 3/4 of threshold, so 50 × (3/4)².
	if score, intensity := EstimateRunningLoad(summary, 30*time.Minute, 180); score == nil || *score != 28.125 || intensity == nil || *intensity != 0.75 {
		t.Fatalf("HR score %v, intensity %v", score, intensity)
	}
	// Without a dated threshold, 30 moving minutes contribute 30 points.
	if score, intensity := EstimateRunningLoad(summary, 30*time.Minute, 0); score == nil || *score != 30 || intensity != nil {
		t.Fatalf("duration score %v, intensity %v", score, intensity)
	}
	if score, _ := EstimateRunningLoad(ActivitySummary{AvgPowerW: new(260)}, 30*time.Minute, 180); score != nil {
		t.Fatal("cycling watts must not produce running load")
	}
	if score, _ := EstimateRunningLoad(summary, 0, 180); score != nil {
		t.Fatal("zero duration produced a score")
	}
}
