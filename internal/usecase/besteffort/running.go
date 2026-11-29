package besteffort

import (
	"time"

	"github.com/opencairn-org/cairn-core/internal/domain"
)

var runningDistanceWindows = []windowSpec{
	{domain.BestEffortMetricPace, domain.BestEffortWindowDistance, 400},
	{domain.BestEffortMetricPace, domain.BestEffortWindowDistance, 1609},
	{domain.BestEffortMetricPace, domain.BestEffortWindowDistance, 3000},
	{domain.BestEffortMetricPace, domain.BestEffortWindowDistance, 15000},
	{domain.BestEffortMetricPace, domain.BestEffortWindowDistance, 21097},
	{domain.BestEffortMetricPace, domain.BestEffortWindowDistance, 30000},
	{domain.BestEffortMetricPace, domain.BestEffortWindowDistance, 42195},
}

func distanceWindowMetres(activityType domain.ActivityType, value int) float64 {
	if activityType == domain.ActivityTypeRun {
		switch value {
		case 1609:
			return 1609.344
		case 21097:
			return 21097.5
		}
	}
	return float64(value)
}

func (uc *ComputeBestEffortsForSource) computeRunning(
	act domain.Activity, src domain.ActivitySource, samples []domain.StreamSample, windows []windowSpec, now time.Time,
) []domain.BestEffort {
	motion := domain.ValidateRunningStream(samples)
	origin := src.Parsed.StartTime
	if origin.IsZero() {
		origin = firstRecordingTime(samples)
	}
	best := make([]domain.BestEffort, len(windows))
	motion.Sections(func(start, end int) {
		points := motionPoints(motion.Legs[start:end])
		for i, window := range windows {
			// Distance efforts use the elapsed clock, including stops,
			// while neither distance nor speed can bridge a recording gap.
			effort, ok := uc.recordingMotionEffort(act, src, samples[start].Timestamp, points, window, now, nil)
			if ok && betterMotionEffort(effort, best[i]) {
				effort.StartOffset = int(effort.Timestamp.Sub(origin).Seconds())
				best[i] = effort
			}
		}
	})
	uc.timedEfforts(effortInput{act: act, src: src, windows: windows, now: now, origin: origin}, samples, best)
	var out []domain.BestEffort
	for _, effort := range best {
		if effort.WindowValue != 0 {
			out = append(out, effort)
		}
	}
	return out
}
