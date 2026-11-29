package domain

import (
	"math"
	"time"
)

// RunningMaxSpeedMps leaves room for sprinting while rejecting motor speeds
// and large GPS jumps. It applies to individual intervals, not race averages.
const RunningMaxSpeedMps = 12.5

// RunningPace returns seconds per kilometre for positive, finite measurements.
func RunningPace(distanceM, seconds float64) *float64 {
	if !(distanceM > 0 && seconds > 0) || math.IsInf(distanceM, 0) || math.IsInf(seconds, 0) {
		return nil
	}
	pace := seconds / (distanceM / 1000)
	if !(pace > 0) || math.IsInf(pace, 0) {
		return nil
	}
	return &pace
}

// ValidateRunningStream retains pauses on the recording clock and splits at
// missing samples, GPS gaps and implausible distance changes. A recording
// without position can use a footpod or treadmill odometer and speed.
func ValidateRunningStream(samples []StreamSample) MotionStream {
	out := MotionStream{Legs: make([]MotionLeg, len(samples))}
	withGPS := false
	for _, s := range samples {
		withGPS = withGPS || s.Latitude != nil || s.Longitude != nil
		out.HasMotion = out.HasMotion || withGPS || s.DistanceM != nil || s.SpeedMps != nil
	}
	gap := cyclingGapLimit(samples)
	for i := 1; i < len(samples); i++ {
		out.Legs[i] = runningLeg(samples[i-1], samples[i], gap, withGPS, out.HasMotion)
	}
	rejectRunningGPSExcursions(samples, out.Legs)
	return out
}

func runningLeg(a, b StreamSample, gap float64, withGPS, withMotion bool) MotionLeg {
	if !ContinuousRecordingLeg(a, b, gap) {
		return MotionLeg{}
	}
	leg := MotionLeg{Seconds: b.Timestamp.Sub(a.Timestamp).Seconds(), Valid: true, HasMotion: withMotion}
	if withGPS {
		from, fromOK := recordingPosition(a)
		to, toOK := recordingPosition(b)
		if !fromOK || !toOK {
			return MotionLeg{}
		}
		leg.DistanceM, leg.HasGPS = HaversineMeters(from, to), true
		if !validRunningSpeed(leg.DistanceM / leg.Seconds) {
			return MotionLeg{}
		}
	}
	return runningMotion(a, b, leg)
}

func runningMotion(a, b StreamSample, leg MotionLeg) MotionLeg {
	switch {
	case !leg.HasMotion:
		return leg
	case a.DistanceM != nil && b.DistanceM != nil:
		leg = runningOdometer(*a.DistanceM, *b.DistanceM, leg)
	case !leg.HasGPS:
		if a.SpeedMps == nil || b.SpeedMps == nil || !validRunningSpeed(*a.SpeedMps) || !validRunningSpeed(*b.SpeedMps) {
			return MotionLeg{}
		}
		leg.DistanceM = (*a.SpeedMps + *b.SpeedMps) * leg.Seconds / 2
	}
	if leg.HasGPS && leg.DistanceM < 0.5*leg.Seconds {
		leg.DistanceM = 0
	}
	return leg
}

func validRunningSpeed(speed float64) bool {
	return speed >= 0 && speed <= RunningMaxSpeedMps
}

func rejectRunningGPSExcursions(samples []StreamSample, legs []MotionLeg) {
	reject := false
	for i := 2; i < len(legs); i++ {
		before, after := legs[i-1], legs[i]
		turn := before.HasGPS && after.HasGPS && before.Seconds+after.Seconds <= 5 &&
			min(before.DistanceM/before.Seconds, after.DistanceM/after.Seconds) >= 5
		if turn {
			from, _ := recordingPosition(samples[i-2])
			to, _ := recordingPosition(samples[i])
			turn = HaversineMeters(from, to) < 0.25*(before.DistanceM+after.DistanceM)
		}
		if reject || turn {
			legs[i-1] = MotionLeg{}
		}
		reject = turn
	}
	if reject {
		legs[len(legs)-1] = MotionLeg{}
	}
}

// EstimateRunningMovingTime requires observed motion for at least 70% of
// the elapsed clock. Duration comes from the device timer when available.
func EstimateRunningMovingTime(samples []StreamSample, elapsed time.Duration) (time.Duration, bool) {
	motion := ValidateRunningStream(samples)
	var observed float64
	for _, leg := range motion.Legs {
		if leg.Valid && leg.HasMotion {
			observed += leg.Seconds
		}
	}
	if elapsed <= 0 || observed < 0.7*elapsed.Seconds() {
		return 0, false
	}
	_, moving, _ := motion.SpeedSummary()
	return min(elapsed, time.Duration(moving*float64(time.Second)).Truncate(time.Second)), true
}

// ValidateSportStream chooses the motion rules after an activity is classified.
func ValidateSportStream(samples []StreamSample, activityType ActivityType) MotionStream {
	if activityType == ActivityTypeRun {
		return ValidateRunningStream(samples)
	}
	return ValidateCyclingStream(samples)
}

func runningOdometer(before, after float64, leg MotionLeg) MotionLeg {
	delta := after - before
	if !(before >= 0) || !validRunningSpeed(delta/leg.Seconds) {
		return MotionLeg{}
	}
	if leg.HasGPS && delta > 1.5*leg.DistanceM+4 {
		return MotionLeg{}
	}
	if !leg.HasGPS || math.Abs(delta-leg.DistanceM) <= max(2, 0.35*leg.DistanceM) {
		leg.DistanceM = delta
	}
	return leg
}
