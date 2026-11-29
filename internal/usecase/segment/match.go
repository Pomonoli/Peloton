// Package segment holds the segment-matching use case. The orchestration
// is thin — the heavy lifting lives in domain (MatchSegment) and in
// postgres (PostGIS spatial filter). This use case glues them together
// with stream IO and persistence.
package segment

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/port"
)

// RankRecomputer refreshes leaderboard ranks; segmentrank.ComputeSegmentRanks satisfies it.
type RankRecomputer interface {
	ExecuteMany(ctx context.Context, segmentIDs []domain.SegmentID) (int, error)
}

// MatchSegmentsForActivity runs the segment-matching pipeline for one
// ActivitySource: read its stream → derive an expanded bounding box →
// pull candidate segments visible to the user → run domain.MatchSegment
// per candidate → write the discovered traversals as SegmentEffort rows
// → refresh the leaderboard rank columns for every touched segment.
//
// Idempotent. Reimports of the same source produce the same efforts
// (modulo algorithm-version drift); the use case wipes prior efforts
// for the source before writing the new set, all in one transaction.
type MatchSegmentsForActivity struct {
	activities port.ActivityAggregateReader
	streams    port.StreamRepo
	segments   port.SegmentEffortStore
	tx         port.TxManager

	// recomputeRanks is invoked once per segment that received a new
	// effort. nil disables the follow-up (suitable for tests).
	recomputeRanks RankRecomputer

	now   func() time.Time
	newID func() uuid.UUID

	// Bbox expansion buffer applied to the activity's stream bbox before
	// the spatial candidate query. Generous default — better to evaluate
	// a few extra segments in Go than to miss a segment whose start lies
	// just outside the strict bbox of a noisy GPS trace.
	bboxBufferMeters float64

	// Tolerance defaults. Per-segment overrides on the Segment override
	// these via EffectiveTolerances.
	tol domain.MatchTolerances

	logger *slog.Logger
}

// NewMatchSegmentsForActivity wires the use case. nil now defaults to
// time.Now (UTC); nil newID defaults to uuid.NewV7. nil logger uses
// slog.Default. tol with zero CorridorM falls back to
// DefaultMatchTolerances. recomputeRanks may be nil — when nil the
// rank-refresh follow-up is skipped (and operators must run it manually
// via /admin/segments/{id}/compute-ranks).
func NewMatchSegmentsForActivity(
	activities port.ActivityAggregateReader,
	streams port.StreamRepo,
	segments port.SegmentEffortStore,
	tx port.TxManager,
	recomputeRanks RankRecomputer,
	now func() time.Time,
	newID func() uuid.UUID,
	tol domain.MatchTolerances,
	logger *slog.Logger,
) *MatchSegmentsForActivity {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	if newID == nil {
		newID = func() uuid.UUID {
			id, err := uuid.NewV7()
			if err != nil {
				return uuid.New()
			}
			return id
		}
	}
	if tol.CorridorM == 0 {
		tol = domain.DefaultMatchTolerances()
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &MatchSegmentsForActivity{
		activities:       activities,
		streams:          streams,
		segments:         segments,
		tx:               tx,
		recomputeRanks:   recomputeRanks,
		now:              now,
		newID:            newID,
		bboxBufferMeters: 250, // ≈ a city block; conservative
		tol:              tol,
		logger:           logger,
	}
}

// Input identifies the source to match against.
type Input struct {
	ActivitySourceID domain.SourceID
}

// Result reports how the match pass concluded.
type Result struct {
	CandidatesEvaluated int
	EffortsWritten      int
	SegmentsRanked      int
	NoStream            bool
	NoGPS               bool
}

// Execute runs the matching pass.
func (uc *MatchSegmentsForActivity) Execute(ctx context.Context, in Input) (Result, error) {
	var res Result
	var touched map[domain.SegmentID]struct{}
	err := uc.tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		res, touched, err = uc.replaceMatches(ctx, in)
		return err
	})
	if err != nil {
		return Result{}, err
	}
	uc.matchRefreshRanks(ctx, in.ActivitySourceID, touched)
	return res, nil
}

func (uc *MatchSegmentsForActivity) replaceMatches(ctx context.Context, in Input) (Result, map[domain.SegmentID]struct{}, error) {
	if lock, ok := uc.segments.(port.SegmentMatchLocker); ok {
		if err := lock.LockSegmentMatch(ctx, in.ActivitySourceID); err != nil {
			return Result{}, nil, fmt.Errorf("lock segment matching: %w", err)
		}
	}
	src, err := uc.activities.GetSource(ctx, in.ActivitySourceID)
	if err != nil {
		return Result{}, nil, fmt.Errorf("load source %s: %w", in.ActivitySourceID, err)
	}
	act, err := uc.activities.GetActivity(ctx, src.ActivityID)
	if err != nil {
		return Result{}, nil, fmt.Errorf("load activity %s: %w", src.ActivityID, err)
	}

	samples, err := uc.recordedSamples(ctx, src)
	if err != nil {
		return Result{}, nil, fmt.Errorf("read stream for %s: %w", in.ActivitySourceID, err)
	}
	touched, err := uc.priorMatchedSegments(ctx, in.ActivitySourceID)
	if err != nil {
		return Result{}, nil, err
	}
	if len(samples) == 0 {
		// Wipe any prior efforts — a reimport that lost its stream should
		// not leave dangling efforts.
		return Result{NoStream: true, SegmentsRanked: len(touched)}, touched, uc.segments.DeleteEffortsForSource(ctx, in.ActivitySourceID)
	}

	minLat, maxLat, minLon, maxLon, ok := domain.SampleBoundingBox(samples)
	if !ok {
		// Stream has no GPS-bearing samples (e.g. an indoor trainer ride
		// with power+HR but no GPS). Wipe any prior efforts and return.
		return Result{NoGPS: true, SegmentsRanked: len(touched)}, touched, uc.segments.DeleteEffortsForSource(ctx, in.ActivitySourceID)
	}

	minLat, maxLat, minLon, maxLon = domain.ExpandBoundingBox(minLat, maxLat, minLon, maxLon, uc.bboxBufferMeters)

	candidates, err := uc.segments.ListSegmentCandidatesForActivity(ctx, act.UserID, act.Type, port.BoundingBox{
		MinLat: minLat, MaxLat: maxLat, MinLon: minLon, MaxLon: maxLon,
	})
	if err != nil {
		return Result{}, nil, fmt.Errorf("list segment candidates: %w", err)
	}

	// Run the in-Go matching algorithm per candidate. The set is small
	// (the bbox filter is selective on a well-tuned PostGIS GIST index)
	// and the algorithm itself is O(N·M) where N is stream length and
	// M is segment-polyline vertex count — both small.
	efforts := uc.matchCandidates(act, src, candidates, samples, touched)

	if err := uc.segments.DeleteEffortsForSource(ctx, in.ActivitySourceID); err != nil {
		return Result{}, nil, fmt.Errorf("replace segment efforts: %w", err)
	}
	for _, e := range efforts {
		if err := uc.segments.SaveSegmentEffort(ctx, e); err != nil {
			return Result{}, nil, fmt.Errorf("persist segment effort: %w", err)
		}
	}

	return Result{
		CandidatesEvaluated: len(candidates),
		EffortsWritten:      len(efforts),
		SegmentsRanked:      len(touched),
	}, touched, nil
}

// recordedSamples treats copied GPS as unavailable to the segment matcher.
func (uc *MatchSegmentsForActivity) recordedSamples(ctx context.Context, src domain.ActivitySource) ([]domain.StreamSample, error) {
	if src.Provider == domain.DerivedActivityProvider {
		return nil, nil
	}
	stream, err := uc.streams.QueryStream(ctx, domain.StreamQuery{
		ActivitySourceID: src.ID, Resolution: domain.StreamResolutionRaw,
	})
	return stream.Samples, err
}

// matchCandidates runs the matcher per candidate segment.
func (uc *MatchSegmentsForActivity) matchCandidates(
	act domain.Activity,
	src domain.ActivitySource,
	candidates []domain.Segment,
	samples []domain.StreamSample,
	touched map[domain.SegmentID]struct{},
) []domain.SegmentEffort {
	sections := [][2]int{{0, len(samples)}}
	var validated domain.MotionStream
	if act.Type == domain.ActivityTypeRide || act.Type == domain.ActivityTypeRun {
		sections = nil
		validated = domain.ValidateSportStream(samples, act.Type)
		validated.Sections(func(start, end int) {
			sections = append(sections, [2]int{start, end})
		})
	}
	var efforts []domain.SegmentEffort
	for _, seg := range candidates {
		if seg.ActivityType != act.Type {
			continue
		}
		polyline, err := seg.DecodedPolyline()
		if err != nil {
			uc.logger.Warn("skipping segment with undecodable polyline",
				"segment_id", seg.ID, "error", err)
			continue
		}
		for _, section := range sections {
			start, end := section[0], section[1]
			efforts = uc.appendSectionEfforts(efforts, act, src, seg, polyline, samples, start, end, touched)
		}
	}
	return efforts
}

// matchRefreshRanks refreshes rank denormalizations as a separate follow-up —
// outside the effort-write transaction so a hiccup in rank recompute can't
// roll back the discovered efforts. Failures log and continue; operators can
// re-run via /admin/segments/{id}/compute-ranks.
func (uc *MatchSegmentsForActivity) matchRefreshRanks(ctx context.Context, sourceID domain.SourceID, touchedSegments map[domain.SegmentID]struct{}) {
	if uc.recomputeRanks == nil || len(touchedSegments) == 0 {
		return
	}
	ids := make([]domain.SegmentID, 0, len(touchedSegments))
	for id := range touchedSegments {
		ids = append(ids, id)
	}
	if processed, rerr := uc.recomputeRanks.ExecuteMany(ctx, ids); rerr != nil {
		uc.logger.Warn("rank refresh partially failed after match",
			"source_id", sourceID,
			"segments_processed", processed,
			"segments_total", len(ids),
			"error", rerr,
		)
	}
}

// buildEffort assembles a SegmentEffort from the activity / source / segment
// context plus the raw match result. Summary metrics over the effort
// window (avg HR, avg power, etc.) are computed in one linear pass.
func (uc *MatchSegmentsForActivity) buildEffort(
	act domain.Activity,
	src domain.ActivitySource,
	seg domain.Segment,
	samples []domain.StreamSample,
	m domain.SegmentMatch,
) domain.SegmentEffort {
	window := samples[m.StartOffset : m.EndOffset+1]
	avgHR, maxHR := avgMaxHR(window)
	avgP := avgPower(window)
	avgC := avgCadence(window)
	var avgS *float64
	if seg.DistanceM > 0 && m.ElapsedSeconds > 0 {
		avgS = new(seg.DistanceM / m.ElapsedSeconds)
	}
	var effortID domain.SegmentEffortID
	if seg.Source == domain.SegmentSourceStravaCatalog {
		effortKey := src.ID.String() + ":" + strconv.Itoa(m.StartOffset)
		effortID = domain.SegmentEffortID(uuid.NewSHA1(seg.ID.UUID(), []byte(effortKey)))
	} else {
		effortID = domain.SegmentEffortID(uc.newID())
	}

	movingS := m.ElapsedSeconds // v1: no pause detection; moving == elapsed
	return domain.SegmentEffort{
		ID:               effortID,
		SegmentID:        seg.ID,
		ActivityID:       act.ID,
		ActivitySourceID: src.ID,
		UserID:           act.UserID,
		StartTime:        samples[m.StartOffset].Timestamp,
		ElapsedS:         m.ElapsedSeconds,
		MovingS:          movingS,
		StartOffset:      m.StartOffset,
		EndOffset:        m.EndOffset,
		AvgHeartRateBpm:  avgHR,
		MaxHeartRateBpm:  maxHR,
		AvgPowerW:        avgP,
		AvgCadence:       avgC,
		AvgSpeedMps:      avgS,
		CreatedAt:        uc.now(),
	}
}

// ---------------------------------------------------------------------------
// Summary helpers — single pass per channel, skipping NULL samples.
// ---------------------------------------------------------------------------

func avgMaxHR(window []domain.StreamSample) (*int, *int) {
	var (
		sum, count, max int
		seen            bool
	)
	for _, s := range window {
		if s.HeartRateBpm == nil {
			continue
		}
		v := int(*s.HeartRateBpm)
		sum += v
		count++
		if !seen || v > max {
			max = v
			seen = true
		}
	}
	if count == 0 {
		return nil, nil
	}
	avg := sum / count
	return &avg, &max
}

func avgPower(window []domain.StreamSample) *int {
	var sum, count int
	for _, s := range window {
		if s.PowerW == nil {
			continue
		}
		sum += int(*s.PowerW)
		count++
	}
	if count == 0 {
		return nil
	}
	avg := sum / count
	return &avg
}

func avgCadence(window []domain.StreamSample) *int {
	var sum, count int
	for _, s := range window {
		if s.Cadence == nil {
			continue
		}
		sum += int(*s.Cadence)
		count++
	}
	if count == 0 {
		return nil
	}
	avg := sum / count
	return &avg
}

func (uc *MatchSegmentsForActivity) priorMatchedSegments(ctx context.Context, sourceID domain.SourceID) (map[domain.SegmentID]struct{}, error) {
	touched := make(map[domain.SegmentID]struct{})
	if index, ok := uc.segments.(port.SegmentEffortSourceIndex); ok && uc.recomputeRanks != nil {
		previous, err := index.ListEffortSegmentsForSource(ctx, sourceID)
		if err != nil {
			return nil, err
		}
		for _, id := range previous {
			touched[id] = struct{}{}
		}
	}
	return touched, nil
}

func (uc *MatchSegmentsForActivity) appendSectionEfforts(efforts []domain.SegmentEffort, act domain.Activity, src domain.ActivitySource, seg domain.Segment, polyline []domain.GeoPoint, samples []domain.StreamSample, start, end int, touched map[domain.SegmentID]struct{}) []domain.SegmentEffort {
	var matches []domain.SegmentMatch
	if seg.Source == domain.SegmentSourceStravaCatalog {
		matches = domain.MatchRecordedSegment(samples[start:end], polyline)
	} else {
		tolerances := uc.tol
		if act.Type == domain.ActivityTypeRun {
			tolerances = domain.MatchTolerances{CorridorM: 12, StartToleranceM: 15, EndToleranceM: 15}
		}
		matches = domain.MatchSegment(samples[start:end], polyline, seg.EffectiveTolerances(tolerances))
	}
	for _, m := range matches {
		if act.Type == domain.ActivityTypeRun && (m.ElapsedSeconds <= 0 || seg.DistanceM/m.ElapsedSeconds > domain.RunningMaxSpeedMps) {
			continue
		}
		m.StartOffset += start
		m.EndOffset += start
		effort := uc.buildEffort(act, src, seg, samples, m)

		efforts = append(efforts, effort)
		touched[seg.ID] = struct{}{}
	}
	return efforts
}
