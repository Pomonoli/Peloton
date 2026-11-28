package domain

import (
	"math"
	"slices"
	"time"
)

// CyclingLeg describes the interval ending at the corresponding raw sample.
// A break has Valid=false. A stationary interval is valid with zero distance.
type CyclingLeg struct {
	Seconds, DistanceM       float64
	Valid, HasMotion, HasGPS bool
}

// CyclingStream holds derived measurements aligned to the original samples.
// Its first leg is always empty.
type CyclingStream struct {
	Legs      []CyclingLeg
	HasMotion bool
}

const (
	CyclingMaxSpeedMps = 36.0 // just under 130 km/h
	cyclingDriftRadius = 12.0
	cyclingMaxGap      = 15
)

func cyclingPosition(s StreamSample) (GeoPoint, bool) {
	if s.Latitude == nil || s.Longitude == nil {
		return GeoPoint{}, false
	}
	lat, lon := *s.Latitude, *s.Longitude
	return GeoPoint{Lat: lat, Lon: lon}, lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180 && (lat != 0 || lon != 0)
}

// ValidateCyclingStream produces a read-only view of a cycling recording.
// Outdoor rides require a continuous GPS fix. Indoor rides can use their
// odometer or trainer speed. Sensor-only rides still have a valid timeline.
func ValidateCyclingStream(samples []StreamSample) CyclingStream {
	return validateCyclingStream(samples, cyclingGapLimit(samples))
}

func validateCyclingStream(samples []StreamSample, maxGap float64) CyclingStream {
	out := CyclingStream{Legs: make([]CyclingLeg, len(samples))}
	withGPS := false
	for _, s := range samples {
		_, position := cyclingPosition(s)
		withGPS = withGPS || s.Latitude != nil || s.Longitude != nil
		out.HasMotion = out.HasMotion || position || s.DistanceM != nil || s.SpeedMps != nil
	}
	for i := 1; i < len(samples); i++ {
		out.Legs[i] = cyclingLeg(samples[i-1], samples[i], maxGap, withGPS, out.HasMotion)
	}
	out.removeSpikes(samples, true)
	if withGPS {
		out.removeDrift(samples)
	}
	return out
}

// CyclingActivityDistance uses validated movement unless a source total is
// corroborated by sparse samples excluded from effort calculations. The
// separate pass keeps the GPS, odometer, and recording-boundary checks.
func CyclingActivityDistance(samples []StreamSample, motion CyclingStream, sourceTotal *float64) *float64 {
	validTotal := sourceTotal != nil && *sourceTotal >= 0 && !math.IsInf(*sourceTotal, 0)
	if !motion.HasMotionIntervals() {
		if validTotal {
			return sourceTotal
		}
		return nil
	}
	distance, _, _ := motion.SpeedSummary()
	if !validTotal || *sourceTotal <= distance {
		return &distance
	}
	total := *sourceTotal
	maxGap := cyclingGapLimit(samples)
	for i := 1; i < len(samples); i++ {
		a, b := samples[i-1], samples[i]
		if b.Timestamp.Sub(a.Timestamp).Seconds() <= maxGap || !ContinuousRecordingLeg(a, b, cyclingMaxGap) {
			continue
		}
		withSparse, _, _ := validateCyclingStream(samples, cyclingMaxGap).SpeedSummary()
		// Allow for GPS chord lengths and small differences between
		// the source's whole-ride total and the sampled track.
		difference := math.Abs(total - withSparse)
		if difference <= max(10, 0.05*total) && difference < total-distance {
			return sourceTotal
		}
		break
	}
	return &distance
}

// HasMotionIntervals distinguishes a measured stop from a recording with
// no continuous position, distance or speed measurements.
func (s CyclingStream) HasMotionIntervals() bool {
	return slices.ContainsFunc(s.Legs, func(leg CyclingLeg) bool { return leg.Valid && leg.HasMotion })
}

// A gap of several missing fixes breaks a dense recording. Allow more time
// for Garmin smart recording and other consistently sparse streams.
func cyclingGapLimit(samples []StreamSample) float64 {
	var intervals [cyclingMaxGap]int
	count := 0
	for i := 1; i < len(samples); i++ {
		dt := samples[i].Timestamp.Sub(samples[i-1].Timestamp).Seconds()
		if dt > 0 && dt <= cyclingMaxGap {
			intervals[int(math.Ceil(dt))-1]++
			count++
		}
	}
	if count >= 5 {
		for i, n := range intervals {
			count -= 2 * n
			if count <= 0 {
				return float64(min(cyclingMaxGap, max(5, 3*(i+1))))
			}
		}
	}
	return cyclingMaxGap
}

func cyclingLeg(a, b StreamSample, maxGap float64, withGPS, withMotion bool) CyclingLeg {
	dt := b.Timestamp.Sub(a.Timestamp).Seconds()
	if !ContinuousRecordingLeg(a, b, maxGap) {
		return CyclingLeg{}
	}

	leg := CyclingLeg{Seconds: dt, Valid: true}
	if !withMotion && !withGPS {
		return leg
	}
	if !withGPS {
		return cyclingMotionLeg(a, b, leg)
	}
	from, fromOK := cyclingPosition(a)
	to, toOK := cyclingPosition(b)
	if !fromOK || !toOK {
		return CyclingLeg{}
	}
	gps := HaversineMeters(from, to)
	if !validCyclingSpeed(gps / dt) {
		return CyclingLeg{}
	}
	leg.DistanceM, leg.HasGPS = gps, true
	leg = cyclingMotionLeg(a, b, leg)
	if gps <= cyclingDriftRadius && (gps/dt < 0.55 || cyclingLowSpeed(a.SpeedMps) && cyclingLowSpeed(b.SpeedMps)) {
		leg.DistanceM = 0
	}
	return leg
}

func cyclingLowSpeed(speed *float64) bool {
	return speed != nil && *speed >= 0 && *speed < 0.8
}

func cyclingMotionLeg(a, b StreamSample, leg CyclingLeg) CyclingLeg {
	leg.HasMotion = true
	if a.DistanceM != nil && b.DistanceM != nil {
		return cyclingOdometerLeg(*a.DistanceM, *b.DistanceM, leg)
	}
	if leg.HasGPS {
		return leg
	}
	if a.SpeedMps == nil || b.SpeedMps == nil || !validCyclingSpeed(*a.SpeedMps) || !validCyclingSpeed(*b.SpeedMps) ||
		!plausibleCyclingChange(*a.SpeedMps, *b.SpeedMps, leg.Seconds) {
		return CyclingLeg{}
	}
	leg.DistanceM = (*a.SpeedMps + *b.SpeedMps) * leg.Seconds / 2
	return leg
}

func cyclingOdometerLeg(before, after float64, leg CyclingLeg) CyclingLeg {
	delta := after - before
	if !(before >= 0 && after >= 0) || !validCyclingSpeed(delta/leg.Seconds) {
		return CyclingLeg{}
	}
	// A frozen odometer can fall back to position. An excessive increment
	// against measured displacement is a discontinuity.
	gps := leg.DistanceM
	if leg.HasGPS && delta > gps*1.5+5 {
		return CyclingLeg{}
	}
	if !leg.HasGPS || (delta >= gps*0.65 && delta <= gps*1.35) {
		leg.DistanceM = delta
	}
	return leg
}

func validCyclingSpeed(speed float64) bool {
	return speed >= 0 && speed <= CyclingMaxSpeedMps
}

func plausibleCyclingChange(before, after, seconds float64) bool {
	change := after - before
	// Compare interval averages at their midpoints. Allow more braking
	// than acceleration and some short-interval GPS noise.
	return change <= 4*seconds+3 && change >= -8*seconds-3
}

func (s CyclingStream) removeSpikes(samples []StreamSample, checkAcceleration bool) {
	var rejectPrevious bool
	for i := 2; i < len(s.Legs); i++ {
		spikeBefore, rejectNext := cyclingSpike(s.Legs[i-1], s.Legs[i], samples[i-2], samples[i], checkAcceleration)
		rejectPrevious = rejectPrevious || spikeBefore
		if rejectPrevious {
			s.Legs[i-1] = CyclingLeg{}
		}
		rejectPrevious = rejectNext
	}
	if rejectPrevious {
		s.Legs[len(s.Legs)-1] = CyclingLeg{}
	}
}

func (s CyclingStream) removeDrift(samples []StreamSample) {
	for start := 0; start+1 < len(samples); {
		anchor, _ := cyclingPosition(samples[start])
		end, path, displacement := start, 0.0, 0.0
		for end+1 < len(samples) && s.Legs[end+1].HasGPS {
			point, _ := cyclingPosition(samples[end+1])
			net := HaversineMeters(anchor, point)
			if net > cyclingDriftRadius {
				break
			}
			end++
			path += s.Legs[end].DistanceM
			displacement = net
		}
		if samples[end].Timestamp.Sub(samples[start].Timestamp) >= 10*time.Second && path > 2*displacement {
			for i := start + 1; i <= end; i++ {
				s.Legs[i].DistanceM = 0
			}
		}
		start = max(start+1, end)
	}
}

// Sections visits contiguous sample ranges [start,end) without crossing
// a rejected interval. Isolated samples cannot contribute an effort.
func (s CyclingStream) Sections(visit func(start, end int)) {
	for start := 0; start < len(s.Legs); {
		end := start + 1
		for end < len(s.Legs) && s.Legs[end].Valid {
			end++
		}
		if end-start > 1 {
			visit(start, end)
		}
		start = end
	}
}

// SpeedSummary returns distance-weighted movement as an average over moving
// time and the fastest valid interval. A complete stop contributes zero.
func (s CyclingStream) SpeedSummary() (distanceM, movingS, maxSpeed float64) {
	for _, leg := range s.Legs {
		if leg.DistanceM > 0 {
			distanceM += leg.DistanceM
			movingS += leg.Seconds
			maxSpeed = max(maxSpeed, leg.DistanceM/leg.Seconds)
		}
	}
	return distanceM, movingS, maxSpeed
}

func cyclingSpike(before, after CyclingLeg, start, end StreamSample, checkAcceleration bool) (rejectBefore, rejectAfter bool) {
	if !before.Valid || !after.Valid || !before.HasMotion || !after.HasMotion {
		return false, false
	}
	v0, v1 := before.DistanceM/before.Seconds, after.DistanceM/after.Seconds
	seconds := before.Seconds + after.Seconds
	// A short high-speed excursion that snaps back is a spike even if its
	// two scalar speeds agree.
	if before.HasGPS && after.HasGPS && seconds <= 5 && min(v0, v1) > 12 {
		a, _ := cyclingPosition(start)
		b, _ := cyclingPosition(end)
		if HaversineMeters(a, b) < 0.35*(before.DistanceM+after.DistanceM) {
			return true, true
		}
	}
	if checkAcceleration && !plausibleCyclingChange(v0, v1, seconds/2) {
		fasterAfter := v1 > v0
		return !fasterAfter, fasterAfter
	}
	return false, false
}
