package activity

import (
	"math"

	"github.com/opencairn-org/cairn-core/internal/domain"
)

func applyRunningSummary(load summaryStreamReader, act *domain.Activity, deriveDistance bool) error {
	if act.Type != domain.ActivityTypeRun {
		return nil
	}
	sanitizeRunningSummary(&act.Summary)
	distanceSource := runningSummarySource(act, domain.FieldGroupDistance)
	speedSource := runningSummarySource(act, domain.FieldGroupSpeed)
	if deriveDistance && distanceSource != (domain.SourceID{}) {
		samples, err := load(distanceSource)
		if err != nil {
			return err
		}
		motion := domain.ValidateRunningStream(samples)
		if motion.HasMotionIntervals() {
			distance, _, _ := motion.SpeedSummary()
			act.Summary.DistanceM = &distance
		}
		if distanceSource == speedSource {
			applyValidatedMaxSpeed(act, motion)
			return nil
		}
	}
	if speedSource == (domain.SourceID{}) {
		return nil
	}
	samples, err := load(speedSource)
	if err != nil {
		return err
	}
	applyValidatedMaxSpeed(act, domain.ValidateRunningStream(samples))
	return nil
}

func runningSummarySource(act *domain.Activity, group domain.FieldGroup) domain.SourceID {
	source, ok := act.MergeProvenance.Winner(group)
	if !ok && act.PrimaryStreamSourceID != nil {
		source = *act.PrimaryStreamSourceID
	}
	return source
}

func sanitizeRunningSummary(summary *domain.ActivitySummary) {
	if peak := summary.MaxSpeedMps; peak != nil && !(*peak >= 0 && *peak <= domain.RunningMaxSpeedMps) {
		summary.MaxSpeedMps = nil
	}
	if distance := summary.DistanceM; distance != nil && (!(*distance >= 0) || math.IsInf(*distance, 0)) {
		summary.DistanceM = nil
	}
}
