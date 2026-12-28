package view

import (
	"sort"

	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/domain/streamalign"
)

// Only apply the Garmin motion-track layout to an activity consisting solely
// of recordings from the same Garmin import pool.
func garminPrimaryStream(act domain.Activity, sources []domain.ActivitySource, streams map[domain.SourceID]domain.Stream) (domain.Stream, bool) {
	if act.Type != domain.ActivityTypeRide || act.PrimaryStreamSourceID == nil || len(sources) < 2 {
		return domain.Stream{}, false
	}
	pool := sources[0].SourceWorkerName
	for _, s := range sources {
		if s.Provider != "garmin" || s.SourceWorkerName != pool || s.Status == domain.SourceStatusDetached {
			return domain.Stream{}, false
		}
	}
	primary, ok := streams[*act.PrimaryStreamSourceID]
	if !ok || len(primary.Samples) < 2 {
		return domain.Stream{}, false
	}
	primary.ActivitySourceID = *act.PrimaryStreamSourceID
	return primary, true
}

func trimGarminGrid(merged *streamalign.MergedStream, primary domain.Stream) {
	start, end := primary.Samples[0].Timestamp, primary.Samples[len(primary.Samples)-1].Timestamp
	first := sort.Search(len(merged.Grid), func(i int) bool { return !merged.Grid[i].Before(start) })
	last := sort.Search(len(merged.Grid), func(i int) bool { return merged.Grid[i].After(end) })
	merged.Grid = merged.Grid[first:last]
	for channel, values := range merged.Channels {
		merged.Channels[channel] = values[first:last]
	}
}

func preferGarminMotion(winners map[domain.StreamChannel]domain.SourceID, primary domain.Stream, streams map[domain.SourceID]domain.Stream) {
	// Keep motion channels on the canonical track; other sensors retain
	// their normal data-driven winners.
	motion := streamalign.PreferredWinners(map[domain.SourceID]domain.Stream{primary.ActivitySourceID: primary}, streams)
	for _, channel := range []domain.StreamChannel{
		domain.StreamChannelLatitude, domain.StreamChannelLongitude, domain.StreamChannelAltitude,
		domain.StreamChannelDistance, domain.StreamChannelSpeed, domain.StreamChannelGrade,
	} {
		if id, ok := motion[channel]; ok {
			winners[channel] = id
		}
	}
}
