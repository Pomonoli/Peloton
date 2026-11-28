package besteffort

import (
	"sort"
	"time"

	"github.com/opencairn-org/cairn-core/internal/domain"
)

type cyclingPoint struct {
	seconds, metres float64
}

func (uc *ComputeBestEffortsForSource) computeCycling(
	act domain.Activity, src domain.ActivitySource, samples []domain.StreamSample, windows []windowSpec, now time.Time,
) []domain.BestEffort {
	if len(samples) < 2 {
		return nil
	}
	origin := act.StartTime
	if !src.Parsed.StartTime.IsZero() {
		origin = src.Parsed.StartTime
	} else if origin.IsZero() {
		origin = firstRecordingTime(samples)
	}
	validated := domain.ValidateCyclingStream(samples)
	e := cyclingEffortInput{act: act, src: src, windows: windows, now: now, origin: origin}
	best := make([]domain.BestEffort, len(windows))
	verified := make([]domain.BestEffort, len(windows))
	validated.Sections(func(start, end int) {
		section, legs := samples[start:end], validated.Legs[start:end]
		points := motionPoints(legs)
		uc.cyclingSectionEfforts(e, section[0].Timestamp, points, nil, best)
		uc.cyclingVerifiedEfforts(e, section, legs, points, verified)
	})
	uc.cyclingSensorEfforts(e, samples, best)
	var out []domain.BestEffort
	for _, effort := range append(best, verified...) {
		if effort.WindowValue > 0 {
			out = append(out, effort)
		}
	}
	return out
}

type cyclingEffortInput struct {
	act         domain.Activity
	src         domain.ActivitySource
	windows     []windowSpec
	now, origin time.Time
}

func (uc *ComputeBestEffortsForSource) cyclingSectionEfforts(e cyclingEffortInput, start time.Time, points []cyclingPoint, profile *downhillProfile, best []domain.BestEffort) {
	moving := movingTimePoints(points)
	var movingProfile *downhillProfile
	if profile != nil {
		copy := *profile
		copy.points = moving
		movingProfile = &copy
	}
	for i, w := range e.windows {
		var effort domain.BestEffort
		var ok bool
		if w.Kind == domain.BestEffortWindowDistance {
			effort, ok = uc.cyclingMotionEffort(e.act, e.src, start, moving, w, e.now, movingProfile)
			if ok {
				offset := elapsedTimeAt(points, moving, effort.Timestamp.Sub(start).Seconds())
				effort.Timestamp = start.Add(time.Duration(offset * float64(time.Second)))
			}
		} else {
			effort, ok = uc.cyclingMotionEffort(e.act, e.src, start, points, w, e.now, profile)
		}
		if ok && betterCyclingEffort(effort, best[i]) {
			effort.DownhillExcluded = profile != nil
			effort.StartOffset = int(effort.Timestamp.Sub(e.origin).Seconds())
			best[i] = effort
		}
	}
}

// Distance records use moving time within validated sections. Keep the
// parallel elapsed clock so a winning effort points to the original sample.
func movingTimePoints(points []cyclingPoint) []cyclingPoint {
	moving := make([]cyclingPoint, len(points))
	for i := 1; i < len(points); i++ {
		seconds := moving[i-1].seconds
		if points[i].metres > points[i-1].metres {
			seconds += points[i].seconds - points[i-1].seconds
		}
		moving[i] = cyclingPoint{seconds, points[i].metres}
	}
	return moving
}

func elapsedTimeAt(elapsed, moving []cyclingPoint, offset float64) float64 {
	// A start on a stopped interval belongs to the first moving leg
	// after it. Allow for nanosecond truncation when storing the offset.
	next := sort.Search(len(moving), func(i int) bool { return moving[i].seconds > offset+1e-9 })
	switch next {
	case 0:
		return elapsed[0].seconds
	case len(moving):
		return elapsed[len(elapsed)-1].seconds
	}
	a, b := moving[next-1].seconds, moving[next].seconds
	return interpolate(elapsed[next-1].seconds, elapsed[next].seconds, max(0, (offset-a)/(b-a)))
}

func (uc *ComputeBestEffortsForSource) cyclingVerifiedEfforts(e cyclingEffortInput, samples []domain.StreamSample, legs []domain.CyclingLeg, points []cyclingPoint, best []domain.BestEffort) {
	for start := 0; start < len(samples); {
		for start < len(samples) && !verifiedElevation(samples[start]) {
			start++
		}
		if start == len(samples) {
			break
		}
		end := start + 1
		for end < len(samples) && verifiedElevation(samples[end]) && legs[end].HasGPS {
			end++
		}
		if end-start >= 2 {
			local := make([]cyclingPoint, end-start)
			for i := range local {
				local[i] = cyclingPoint{points[start+i].seconds - points[start].seconds, points[start+i].metres - points[start].metres}
			}
			profile := newDownhillProfile(samples[start:end], local)
			uc.cyclingSectionEfforts(e, samples[start].Timestamp, local, &profile, best)
		}
		start = end
	}
}

func (uc *ComputeBestEffortsForSource) cyclingSensorEfforts(e cyclingEffortInput, samples []domain.StreamSample, best []domain.BestEffort) {
	for i, w := range e.windows {
		if w.Kind != domain.BestEffortWindowDuration || w.Metric == domain.BestEffortMetricSpeed {
			continue
		}
		if effort, ok := uc.timedSensorEffort(e.act, e.src, samples, w, e.now); ok {
			effort.StartOffset = int(effort.Timestamp.Sub(e.origin).Seconds())
			best[i] = effort
		}
	}
}

func motionPoints(legs []domain.CyclingLeg) []cyclingPoint {
	points := make([]cyclingPoint, len(legs))
	for i := 1; i < len(legs); i++ {
		leg := legs[i]
		points[i] = cyclingPoint{points[i-1].seconds + leg.Seconds, points[i-1].metres + leg.DistanceM}
	}
	return points
}

func betterCyclingEffort(candidate, current domain.BestEffort) bool {
	if current.WindowValue == 0 {
		return true
	}
	if candidate.Metric == domain.BestEffortMetricPace {
		return candidate.AchievedValue < current.AchievedValue
	}
	return candidate.AchievedValue > current.AchievedValue
}

func (uc *ComputeBestEffortsForSource) cyclingMotionEffort(
	act domain.Activity, src domain.ActivitySource, start time.Time, points []cyclingPoint, w windowSpec, now time.Time, profile *downhillProfile,
) (domain.BestEffort, bool) {
	byDistance := w.Kind == domain.BestEffortWindowDistance && w.Metric == domain.BestEffortMetricPace
	if !byDistance && (w.Kind != domain.BestEffortWindowDuration || w.Metric != domain.BestEffortMetricSpeed) {
		return domain.BestEffort{}, false
	}
	var offset, elapsed, distance float64
	if profile == nil {
		offset, elapsed, distance = fastestCyclingWindow(points, float64(w.Value), byDistance)
	} else {
		offset, elapsed, distance = profile.fastestWindow(float64(w.Value), byDistance)
	}
	if elapsed <= 0 || distance <= 0 {
		return domain.BestEffort{}, false
	}
	value := distance / elapsed
	if byDistance {
		value = 1000 * elapsed / distance
	}
	return domain.BestEffort{
		ID: domain.BestEffortID(uc.newID()), ActivityID: act.ID, ActivitySourceID: src.ID, UserID: act.UserID,
		ActivityType: act.Type, Discipline: act.Discipline, Metric: w.Metric, WindowKind: w.Kind, WindowValue: w.Value,
		AchievedValue: value, DurationS: elapsed, DistanceM: &distance, Timestamp: start.Add(time.Duration(offset * float64(time.Second))),
		CreatedAt: now,
	}, true
}

// Without eligibility constraints, an optimum has at least one endpoint on a sample.
// Scan both ways to consider every such endpoint in O(n) per window.
func fastestCyclingWindow(points []cyclingPoint, width float64, byDistance bool) (offset, elapsed, distance float64) {
	if len(points) < 2 || width <= 0 {
		return 0, 0, 0
	}
	last := points[len(points)-1]
	if (byDistance && last.metres < width) || (!byDistance && last.seconds < width) {
		return 0, 0, 0
	}
	var best cyclingWindow
	scanCyclingWindows(points, width, byDistance, 0, len(points), 1, &best)
	scanCyclingWindows(points, width, byDistance, len(points)-1, -1, -1, &best)
	return best.offset, best.elapsed, best.distance
}

type cyclingWindow struct{ offset, elapsed, distance float64 }

func scanCyclingWindows(points []cyclingPoint, width float64, byDistance bool, index, limit, step int, best *cyclingWindow) {
	coordinates := func(i int) (float64, float64) {
		p := points[i]
		if byDistance {
			return p.metres * float64(step), p.seconds * float64(step)
		}
		return p.seconds * float64(step), p.metres * float64(step)
	}
	end := index + step
	for left := index; end != limit; left += step {
		x, y := coordinates(left)
		target := x + width
		if end == left {
			end += step
		}
		for end != limit {
			xEnd, yEnd := coordinates(end)
			if xEnd >= target {
				xPrev, yPrev := coordinates(end - step)
				fraction := (target - xPrev) / (xEnd - xPrev)
				yTarget := yPrev + (yEnd-yPrev)*fraction
				best.consider(x, y, target, yTarget, width, byDistance)
				break
			}
			end += step
		}
	}
}

func (best *cyclingWindow) consider(x, y, target, yTarget, width float64, byDistance bool) {
	span := yTarget - y
	if byDistance && span > 0 && (best.elapsed == 0 || span < best.elapsed) {
		*best = cyclingWindow{max(y, -yTarget), span, width}
	}
	if !byDistance && span > best.distance {
		*best = cyclingWindow{max(x, -target), width, span}
	}
}
