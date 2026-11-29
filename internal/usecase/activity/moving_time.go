package activity

import (
	"context"
	"errors"
	"time"

	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/port"
)

func canEstimateMovingTime(act *domain.Activity) bool {
	return act.ElapsedDuration > 0 && (act.Type == domain.ActivityTypeRide || act.Type == domain.ActivityTypeRun || act.Type == domain.ActivityTypeWorkout)
}

func needsGPSMovingTime(act *domain.Activity, source domain.ActivitySource) bool {
	if !canEstimateMovingTime(act) || source.Status == domain.SourceStatusDetached {
		return false
	}
	// Untyped GPX uploads use the workout classification. Manual entries
	// and other provider summaries can carry authoritative moving time.
	switch source.Provider {
	case "garmin":
		return (act.Type == domain.ActivityTypeRide || act.Type == domain.ActivityTypeRun) &&
			(source.Parsed.MovingDuration >= source.Parsed.ElapsedDuration ||
				(source.Parsed.MovingDuration <= 0 && source.SourceWorkerName != "garmin-connect"))
	case "upload":
		return (act.Type == domain.ActivityTypeRide || act.Type == domain.ActivityTypeRun || source.Parsed.Type == domain.ActivityTypeWorkout) &&
			source.Parsed.MovingDuration >= source.Parsed.ElapsedDuration
	default:
		return false
	}
}

func applyGPSMovingTime(act *domain.Activity, samples []domain.StreamSample) bool {
	if act.Type == domain.ActivityTypeRun {
		moving, ok := domain.EstimateRunningMovingTime(samples, act.ElapsedDuration)
		if ok {
			act.MovingDuration = moving
		}
		return ok
	}
	if moving, ok := domain.EstimateGPSMovingTime(samples, act.ElapsedDuration, nil); ok {
		act.MovingDuration = moving
		return true
	}
	return false
}

func applyMovingTime(ctx context.Context, act *domain.Activity, sources []domain.ActivitySource, load summaryStreamReader, archive port.ActivityTimingArchive) error {
	winner, ok := act.MergeProvenance.Winner(domain.FieldGroupDuration)
	if !ok {
		return nil
	}
	for _, source := range sources {
		if source.ID != winner || !needsGPSMovingTime(act, source) {
			continue
		}
		return applySourceMovingTime(ctx, act, source, load, archive)
	}
	return nil
}

type activityTimingStore interface {
	GetActivity(context.Context, domain.ActivityID) (domain.Activity, error)
	ListSourcesForActivity(context.Context, domain.ActivityID) ([]domain.ActivitySource, error)
	SaveActivityTiming(context.Context, domain.Activity) error
}

// refreshActivityTiming updates canonical moving time and its derived metrics.
// The caller serializes this with owner activity updates.
func (uc *RecomputeActivityFromSources) refreshActivityTiming(ctx context.Context, store activityTimingStore, streams port.StreamRepo, overrides port.ClassificationOverrideRepo, archive port.ActivityTimingArchive, id domain.ActivityID) (bool, error) {
	act, err := store.GetActivity(ctx, id)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && act.IsDeleted()) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	beforeMoving, beforeSpeed := act.MovingDuration, act.Summary.AvgSpeedMps
	before := act.Summary
	winner, _ := act.MergeProvenance.Winner(domain.FieldGroupTrainingLoad)
	sources, err := store.ListSourcesForActivity(ctx, id)
	if err != nil {
		return false, err
	}
	if err := refreshCanonicalMovingTime(ctx, &act, streams, overrides, archive, sources); err != nil {
		return false, err
	}
	act.RecalculateAverageSpeed()
	if err := uc.refreshTrainingStress(ctx, &act, sources); err != nil {
		return false, err
	}
	next, _ := act.MergeProvenance.Winner(domain.FieldGroupTrainingLoad)
	if act.MovingDuration == beforeMoving && sameMetric(beforeSpeed, act.Summary.AvgSpeedMps) &&
		winner == next && sameMetric(before.TSS, act.Summary.TSS) &&
		sameMetric(before.IntensityFactor, act.Summary.IntensityFactor) {
		return false, nil
	}
	if err := store.SaveActivityTiming(ctx, act); err != nil {
		return false, err
	}
	return true, nil
}

func applySourceMovingTime(ctx context.Context, act *domain.Activity, source domain.ActivitySource, load summaryStreamReader, archive port.ActivityTimingArchive) error {
	if archive != nil {
		moving, found, err := archive.FITMovingTime(ctx, source)
		if err != nil {
			return err
		}
		if found {
			act.MovingDuration = min(moving, act.ElapsedDuration).Truncate(time.Second)
			return nil
		}
	}
	samples, err := load(source.ID)
	if err != nil {
		return err
	}
	if !applyGPSMovingTime(act, samples) && archive != nil && act.Type != domain.ActivityTypeRun {
		moving, found, err := archive.GPXMovingTime(ctx, source)
		if err != nil {
			return err
		}
		if found {
			act.MovingDuration = min(moving, act.ElapsedDuration).Truncate(time.Second)
		}
	}
	return nil
}

func refreshCanonicalMovingTime(ctx context.Context, act *domain.Activity, streams port.StreamRepo, overrides port.ClassificationOverrideRepo, archive port.ActivityTimingArchive, sources []domain.ActivitySource) error {
	if canEstimateMovingTime(act) && !act.ProviderRestricted {
		overlay, err := loadClassificationOverride(ctx, overrides, act.ID)
		if err != nil {
			return err
		}
		if overlay.MovingDuration == nil {
			canonical, _ := domain.CanonicalSources(sources)
			if err := applyMovingTime(ctx, act, canonical, newSummaryStreamReader(ctx, streams), archive); err != nil {
				return err
			}
		}
	}
	return nil
}
