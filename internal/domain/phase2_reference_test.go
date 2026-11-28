package domain

import (
	"math"
	"testing"
	"time"
)

func TestReferenceZoneIntervals(t *testing.T) {
	start := time.Date(2026, 10, 25, 0, 59, 59, 0, time.UTC)
	at := func(seconds int) time.Time { return start.Add(time.Duration(seconds) * time.Second) }
	samples := []StreamSample{
		{Timestamp: at(0), PowerW: new(int16(0)), HeartRateBpm: new(int16(100))},
		{Timestamp: at(2), PowerW: new(int16(200)), HeartRateBpm: new(int16(160))},
		{Timestamp: at(7), PowerW: new(int16(200)), HeartRateBpm: new(int16(160))},
		{Timestamp: at(60), PowerW: new(int16(200)), HeartRateBpm: new(int16(160))},
	}
	zones := ComputeZones(samples, func(key AthleteMetricKey) (float64, bool) {
		return 200, key == AthleteFTPWatts || key == AthleteThresholdHR
	})
	// Two seconds in recovery, five in FTP's threshold band and LTHR's
	// recovery band, no credit during the outage or after the last sample.
	if zones.Power == nil || zones.Power.TotalSeconds != 7 ||
		zones.Power.Zones[0].Seconds != 2 || zones.Power.Zones[3].Seconds != 5 ||
		zones.HR == nil || zones.HR.TotalSeconds != 7 || zones.HR.Zones[0].Seconds != 7 {
		t.Fatalf("want 7 recorded seconds per channel, got power %+v and HR %+v", zones.Power, zones.HR)
	}
}

func TestReferenceTrainingStress(t *testing.T) {
	// 30 min at 150/200 = 0.75 FTP: 50 × 0.75² = 28.125.
	// 45 min at 120/160 = 0.75 LTHR: 75 × 0.75² = 42.1875.
	// Two hours at default 0.70: 200 × 0.70² = 98.
	thresholds := AthleteThresholds{FTPWatts: 200, ThresholdHRBpm: 160}
	for _, tc := range []struct {
		summary  ActivitySummary
		duration time.Duration
		want     float64
	}{
		{ActivitySummary{NormalizedPowerW: new(150), AvgPowerW: new(200), AvgHeartRateBpm: new(160)}, 30 * time.Minute, 28.125},
		{ActivitySummary{AvgHeartRateBpm: new(120)}, 45 * time.Minute, 42.1875},
		{ActivitySummary{}, 2 * time.Hour, 98},
	} {
		got, _, ok := EstimateTSS(tc.summary, tc.duration, thresholds)
		if !ok || math.Abs(got-tc.want) > 1e-10 {
			t.Errorf("score = %v (%t), want %v", got, ok, tc.want)
		}
	}
}

func TestReferenceNoUsableMotionIsUnknown(t *testing.T) {
	start := time.Unix(1700000000, 0)
	withoutCoverage := []StreamSample{
		{Timestamp: start, DistanceM: new(0.0)},
		{Timestamp: start.Add(time.Minute), DistanceM: new(200.0)},
	}
	motion := ValidateCyclingStream(withoutCoverage)
	if got := CyclingActivityDistance(withoutCoverage, motion, nil); got != nil {
		t.Errorf("distance %v across an outage, want missing", *got)
	}
	if got := CyclingActivityDistance(withoutCoverage, motion, new(200.0)); got == nil || *got != 200 {
		t.Errorf("distance %v, want provider total with no usable intervals", got)
	}
	if got := ActivityAverageSpeed(new(0.0), time.Minute); got == nil || *got != 0 {
		t.Errorf("average speed %v, want measured zero with known duration", got)
	}
}
