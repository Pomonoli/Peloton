package domain

import (
	"math"
	"testing"
	"time"
)

func TestRunningPaceReference(t *testing.T) {
	// 5 km in 25 min plus 10 km in 60 min is 5:40/km over 15 km.
	if pace := RunningPace(15000, 85*60); pace == nil || *pace != 340 {
		t.Fatalf("weighted pace = %v", pace)
	}
	for _, distance := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if RunningPace(distance, 60) != nil {
			t.Errorf("pace for invalid distance %v", distance)
		}
	}
	if RunningPace(1000, 0) != nil {
		t.Fatal("pace for zero moving time")
	}
}

func TestRunningMotionReference(t *testing.T) {
	start := time.Unix(0, 0)
	samples := []StreamSample{
		{Timestamp: start, DistanceM: new(0.0)},
		{Timestamp: start.Add(10 * time.Second), DistanceM: new(30.0)},
		{Timestamp: start.Add(15 * time.Second), DistanceM: new(30.0)},
		{Timestamp: start.Add(25 * time.Second), DistanceM: new(70.0)},
		{Timestamp: start.Add(26 * time.Second), DistanceM: new(100.0)},
	}
	stream := ValidateRunningStream(samples)
	distance, moving, peak := stream.SpeedSummary()
	if distance != 70 || moving != 20 || peak != 4 || stream.Legs[4].Valid {
		t.Fatalf("distance %v, moving %v, peak %v, last interval %+v", distance, moving, peak, stream.Legs[4])
	}
	if moving, ok := EstimateRunningMovingTime(samples, 26*time.Second); !ok || moving != 20*time.Second {
		t.Fatalf("estimated moving time %v, %v", moving, ok)
	}
	if _, ok := EstimateRunningMovingTime(samples, time.Minute); ok {
		t.Fatal("accepted insufficient coverage")
	}
}
