package fileimport

import (
	"math"

	cairnv1 "github.com/opencairn-org/cairn-core/gen/proto/cairn/v1"
)

func recordingSeconds(a, b samplePoint) float64 {
	dt := b.Time.Sub(a.Time).Seconds()
	if a.Time.IsZero() || b.Time.IsZero() || dt <= 0 || dt > 15 {
		return 0
	}
	return dt
}

func usableSensor(value *int, minimum int) bool {
	return value != nil && *value >= minimum && *value <= math.MaxInt16
}

type fileSensorSummary struct {
	integral, seconds float64
	peak              *int32
}

func (s *fileSensorSummary) add(before, after *int, seconds float64, minimum int) {
	if !usableSensor(after, minimum) {
		return
	}
	value := clampInt32(*after)
	if s.peak == nil || value > *s.peak {
		s.peak = &value
	}
	if seconds > 0 && usableSensor(before, minimum) {
		s.integral += (float64(*before) + float64(*after)) * seconds / 2
		s.seconds += seconds
	}
}

func (s fileSensorSummary) average() *int32 {
	if s.seconds == 0 {
		return nil
	}
	return new(clampInt32(int(math.Round(s.integral / s.seconds))))
}

func (c *columns) summary(points []samplePoint) *cairnv1.ActivitySummary {
	summary := &cairnv1.ActivitySummary{}
	if c.haveDist {
		for i := len(c.dist) - 1; i >= 0; i-- {
			if !math.IsNaN(c.dist[i]) {
				summary.DistanceM = &c.dist[i]
				break
			}
		}
	}
	if c.haveAlt {
		c.summarizeElevation(summary, points)
	}
	var heartRate, power, cadence fileSensorSummary
	var before samplePoint
	for _, after := range points {
		dt := recordingSeconds(before, after)
		heartRate.add(before.HR, after.HR, dt, 1)
		power.add(before.Power, after.Power, dt, 0)
		cadence.add(before.Cad, after.Cad, dt, 0)
		before = after
	}
	summary.AvgHeartRateBpm, summary.MaxHeartRateBpm = heartRate.average(), heartRate.peak
	summary.AvgPowerW, summary.MaxPowerW = power.average(), power.peak
	summary.AvgCadence, summary.MaxCadence = cadence.average(), cadence.peak
	return summary
}

func (c *columns) summarizeElevation(summary *cairnv1.ActivitySummary, points []samplePoint) {
	minimum, maximum := math.Inf(1), math.Inf(-1)
	var climb, descent elevationTrend
	var covered bool
	for i, now := range c.alt {
		if math.IsNaN(now) {
			continue
		}
		minimum, maximum = min(minimum, now), max(maximum, now)
		if i == 0 || !elevationInterval(c.alt[i-1], now, recordingSeconds(points[i-1], points[i])) {
			climb.reset(now)
			descent.reset(-now)
			continue
		}
		covered = true
		climb.add(now)
		descent.add(-now)
	}
	summary.MinElevationM, summary.MaxElevationM = &minimum, &maximum
	if covered {
		summary.ElevationGainM, summary.ElevationLossM = new(climb.gain()), new(descent.gain())
	}
}

func elevationInterval(before, after, seconds float64) bool {
	return seconds > 0 && math.Abs(after-before) <= 8*seconds
}

// A 3 m reversal closes a trend. Smaller fluctuations do not split the
// same climb or descent into multiple contributions.
type elevationTrend struct {
	bottom, peak, total float64
	rising              bool
}

func (t *elevationTrend) reset(height float64) {
	t.total = t.gain()
	t.bottom, t.peak, t.rising = height, height, false
}

func (t *elevationTrend) add(height float64) {
	const noiseM = 3
	if t.rising {
		t.peak = max(t.peak, height)
		if t.peak-height >= noiseM {
			t.reset(height)
		}
		return
	}
	t.bottom = min(t.bottom, height)
	if height-t.bottom >= noiseM {
		t.peak, t.rising = height, true
	}
}

func (t elevationTrend) gain() float64 {
	if t.rising {
		return t.total + t.peak - t.bottom
	}
	return t.total
}
