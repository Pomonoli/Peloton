package domain

import (
	"math"
	"time"
)

// EstimateRunningLoad uses a runner's dated threshold heart rate. Its scale
// is 100 points for one moving hour at threshold. Average HR is an estimate
// of whole-session intensity; it does not reconstruct interval-by-interval
// stress. Without usable HR, use unweighted moving minutes as a low-confidence
// duration estimate, provided there is evidence of a distance recording.
func EstimateRunningLoad(summary ActivitySummary, moving time.Duration, thresholdHR float64) (score, intensity *float64) {
	if moving <= 0 {
		return nil, nil
	}
	if positiveSensor(summary.AvgHeartRateBpm) && *summary.AvgHeartRateBpm <= 250 && thresholdHR >= 80 && thresholdHR <= 230 {
		ratio := math.Min(float64(*summary.AvgHeartRateBpm)/thresholdHR, 1.2)
		return new(100 * moving.Hours() * ratio * ratio), &ratio
	}
	if summary.DistanceM == nil || !(*summary.DistanceM > 0) || math.IsInf(*summary.DistanceM, 0) {
		return nil, nil
	}
	return new(moving.Minutes()), nil
}
