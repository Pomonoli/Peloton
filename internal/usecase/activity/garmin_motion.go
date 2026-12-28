package activity

import (
	"slices"

	"github.com/opencairn-org/cairn-core/internal/domain"
)

// garminMotionOverrides returns transient, never persisted field choices for
// overlapping Garmin recordings. Densest raw GPS track wins within the same
// import pool; original sources, heart rate, power, and manual pins stay intact.
func garminMotionOverrides(load summaryStreamReader, merged domain.Activity, sources []domain.ActivitySource, pins map[domain.FieldGroup]domain.SourceID) (map[domain.FieldGroup]domain.SourceID, error) {
	if _, pinned := pins[domain.FieldGroupGPSTrack]; pinned {
		return nil, nil
	}
	primary, candidates := garminMotionCandidates(merged, sources)
	if len(candidates) < 2 {
		return nil, nil
	}
	best, bestCount, err := bestGarminGPS(load, primary, candidates)
	if err != nil {
		return nil, err
	}
	if bestCount < 10 {
		return nil, nil
	}
	return garminMotionPins(merged, best, candidates, pins), nil
}

func garminMotionCandidates(merged domain.Activity, sources []domain.ActivitySource) (domain.ActivitySource, []domain.ActivitySource) {
	if merged.Type != domain.ActivityTypeRide || merged.PrimaryStreamSourceID == nil {
		return domain.ActivitySource{}, nil
	}
	i := slices.IndexFunc(sources, func(s domain.ActivitySource) bool { return s.ID == *merged.PrimaryStreamSourceID })
	if i < 0 || sources[i].Provider != "garmin" {
		return domain.ActivitySource{}, nil
	}
	primary := sources[i]
	candidates := make([]domain.ActivitySource, 0, len(sources))
	for _, s := range sources {
		if s.Provider == "garmin" && s.SourceWorkerName == primary.SourceWorkerName && s.Parsed.Type == domain.ActivityTypeRide && s.Parsed.HasStream {
			candidates = append(candidates, s)
		}
	}
	return primary, candidates
}

func bestGarminGPS(load summaryStreamReader, primary domain.ActivitySource, candidates []domain.ActivitySource) (domain.ActivitySource, int, error) {
	best, bestCount := primary, -1
	for _, s := range candidates {
		samples, err := load(s.ID)
		if err != nil {
			return domain.ActivitySource{}, 0, err
		}
		count := countGarminGPS(samples)
		if count > bestCount || (count == bestCount && s.ID == primary.ID) {
			best, bestCount = s, count
		}
	}
	return best, bestCount, nil
}

func countGarminGPS(samples []domain.StreamSample) int {
	count := 0
	for _, sample := range samples {
		if sample.Latitude != nil && sample.Longitude != nil {
			count++
		}
	}
	return count
}

func garminMotionPins(merged domain.Activity, best domain.ActivitySource, candidates []domain.ActivitySource, pins map[domain.FieldGroup]domain.SourceID) map[domain.FieldGroup]domain.SourceID {
	result := make(map[domain.FieldGroup]domain.SourceID, len(pins)+7)
	for field, id := range pins {
		result[field] = id
	}
	for _, field := range []domain.FieldGroup{
		domain.FieldGroupGPSTrack, domain.FieldGroupTime, domain.FieldGroupDuration,
		domain.FieldGroupDistance, domain.FieldGroupElevation, domain.FieldGroupSpeed, domain.FieldGroupLaps,
	} {
		if _, pinned := pins[field]; pinned || !best.Parsed.Provides(field) {
			continue
		}
		winner, ok := merged.MergeProvenance.Winner(field)
		if ok && slices.ContainsFunc(candidates, func(s domain.ActivitySource) bool { return s.ID == winner }) {
			result[field] = best.ID
		}
	}
	return result
}
