package inmem

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/port"
)

// ActivityRepo is an in-memory slice of port.ActivityRepo for tests: the
// activity/source rows plus the match bookkeeping the recluster and source
// action use cases touch. Methods it does not implement are inherited from the
// embedded interface and panic when called, surfacing a missing fake method.
type ActivityRepo struct {
	port.ActivityRepo
	mu          sync.Mutex
	Activities  map[domain.ActivityID]domain.Activity
	Sources     map[domain.SourceID]domain.ActivitySource
	Redirects   map[domain.ActivityID]domain.ActivityID
	Constraints []domain.MatchConstraint
	MatchState  map[domain.ActivityID]string
	// ReimportStatus records SetSourceReimportStatus calls per source.
	ReimportStatus map[domain.SourceID]domain.ReimportStatus
}

// NewActivityRepo returns an empty repo.
func NewActivityRepo() *ActivityRepo {
	return &ActivityRepo{
		Activities:     map[domain.ActivityID]domain.Activity{},
		Sources:        map[domain.SourceID]domain.ActivitySource{},
		Redirects:      map[domain.ActivityID]domain.ActivityID{},
		MatchState:     map[domain.ActivityID]string{},
		ReimportStatus: map[domain.SourceID]domain.ReimportStatus{},
	}
}

func (r *ActivityRepo) GetActivity(_ context.Context, id domain.ActivityID) (domain.Activity, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.Activities[id]
	if !ok {
		return domain.Activity{}, domain.ErrNotFound
	}
	return a, nil
}

func (r *ActivityRepo) SaveActivity(_ context.Context, a domain.Activity) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Activities[a.ID] = a
	return nil
}

func (r *ActivityRepo) SoftDeleteActivity(_ context.Context, id domain.ActivityID, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	a := r.Activities[id]
	a.ID = id
	t := at
	a.DeletedAt = &t
	r.Activities[id] = a
	return nil
}

func (r *ActivityRepo) ActivityTotals(ctx context.Context, userID domain.UserID) (port.ActivityTotalsResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out port.ActivityTotalsResult
	for _, a := range r.Activities {
		if readableActivity(ctx, a, userID) {
			out.Count++
		}
	}
	return out, nil
}

func (r *ActivityRepo) ActivityTotalsForRange(ctx context.Context, userID domain.UserID, start, end time.Time) (port.ActivityTotalsResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out port.ActivityTotalsResult
	for _, a := range r.Activities {
		if !readableActivity(ctx, a, userID) || a.StartTime.Before(start) || !a.StartTime.Before(end) {
			continue
		}
		out.Count++
		if a.Summary.DistanceM != nil {
			out.DistanceM += *a.Summary.DistanceM
		}
		if a.Summary.ElevationGainM != nil {
			out.ElevationGainM += *a.Summary.ElevationGainM
		}
		out.MovingS += a.MovingDuration.Seconds()
	}
	return out, nil
}

func (r *ActivityRepo) ListActivitiesForUser(ctx context.Context, userID domain.UserID, start, end time.Time) ([]domain.Activity, error) {
	activities := slices.DeleteFunc(r.live(ctx, userID), func(a domain.Activity) bool {
		return a.StartTime.Before(start) || a.StartTime.After(end)
	})
	slices.Reverse(activities)
	return activities, nil
}

func (r *ActivityRepo) ListRecentActivitiesForUser(ctx context.Context, userID domain.UserID, limit int) ([]domain.Activity, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Activity
	for _, a := range r.Activities {
		if a.UserID == userID && a.DeletedAt == nil && (!port.IsCommunityActivityRead(ctx) || (!a.HiddenByAdmin && !a.ProviderRestricted)) {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartTime.After(out[j].StartTime) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *ActivityRepo) GetSource(_ context.Context, id domain.SourceID) (domain.ActivitySource, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.Sources[id]
	if !ok {
		return domain.ActivitySource{}, domain.ErrNotFound
	}
	return s, nil
}

func (r *ActivityRepo) SaveSource(_ context.Context, s domain.ActivitySource) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Sources[s.ID] = s
	return nil
}

func (r *ActivityRepo) ListSourcesForActivity(ctx context.Context, id domain.ActivityID) ([]domain.ActivitySource, error) {
	sources := r.sourcesOf(id, false)
	if port.IsCommunityActivityRead(ctx) {
		sources = slices.DeleteFunc(sources, func(s domain.ActivitySource) bool {
			return domain.ProviderDataRestricted(s.Provider)
		})
	}
	return sources, nil
}

func (r *ActivityRepo) ListSourcesForAccount(_ context.Context, acct domain.ExternalAccountID) ([]domain.ActivitySource, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.ActivitySource
	for _, s := range r.Sources {
		if s.ExternalAccountID != nil && *s.ExternalAccountID == acct && s.Status != domain.SourceStatusDetached {
			out = append(out, s)
		}
	}
	return out, nil
}

func (r *ActivityRepo) ListAllSourcesForActivity(_ context.Context, id domain.ActivityID) ([]domain.ActivitySource, error) {
	return r.sourcesOf(id, true), nil
}

func (r *ActivityRepo) sourcesOf(id domain.ActivityID, includeDetached bool) []domain.ActivitySource {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.ActivitySource
	for _, s := range r.Sources {
		if s.ActivityID != id {
			continue
		}
		if !includeDetached && s.Status == domain.SourceStatusDetached {
			continue
		}
		out = append(out, s)
	}
	return out
}

func (r *ActivityRepo) DetachSource(_ context.Context, id domain.SourceID, reason string, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.Sources[id]
	if !ok {
		return domain.ErrNotFound
	}
	s.Status = domain.SourceStatusDetached
	s.StatusReason = reason
	s.UpdatedAt = at
	r.Sources[id] = s
	return nil
}

func (r *ActivityRepo) ReassignSource(_ context.Context, sourceID domain.SourceID, newActivityID domain.ActivityID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.Sources[sourceID]
	s.ActivityID = newActivityID
	r.Sources[sourceID] = s
	return nil
}

func (r *ActivityRepo) SetSourceReimportStatus(_ context.Context, id domain.SourceID, status domain.ReimportStatus, reason string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ReimportStatus[id] = status
	if s, ok := r.Sources[id]; ok {
		s.ReimportStatus = status
		s.ReimportStatusReason = reason
		r.Sources[id] = s
	}
	return nil
}

func (r *ActivityRepo) SetSourceRawBlob(_ context.Context, id domain.SourceID, blobID, contentType string, sizeBytes int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.Sources[id]
	s.RawBlobID, s.RawContentType, s.RawSizeBytes = blobID, contentType, sizeBytes
	r.Sources[id] = s
	return nil
}

func (r *ActivityRepo) SetActivityMatchState(_ context.Context, id domain.ActivityID, confidence string, _ bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.MatchState[id] = confidence
	return nil
}

func (r *ActivityRepo) AddActivityRedirect(_ context.Context, oldID, newID domain.ActivityID, _ string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Redirects[oldID] = newID
	return nil
}

func (r *ActivityRepo) ListMatchConstraints(_ context.Context, userID domain.UserID) ([]domain.MatchConstraint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.MatchConstraint
	for _, c := range r.Constraints {
		if c.UserID == userID {
			out = append(out, c)
		}
	}
	return out, nil
}

func (r *ActivityRepo) AddMatchConstraint(_ context.Context, c domain.MatchConstraint) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c.ID == (domain.MatchConstraintID{}) {
		c.ID = domain.MatchConstraintID(uuid.New())
	}
	if c.SourceA.String() > c.SourceB.String() {
		c.SourceA, c.SourceB = c.SourceB, c.SourceA
	}
	for i, e := range r.Constraints {
		if e.SourceA == c.SourceA && e.SourceB == c.SourceB {
			if c.Kind != domain.ConstraintSuspectedDuplicate {
				r.Constraints[i].Kind, r.Constraints[i].Reason = c.Kind, c.Reason
			}
			return nil
		}
	}
	r.Constraints = append(r.Constraints, c)
	return nil
}

func (r *ActivityRepo) ListSourceRecordsInBucket(_ context.Context, userID domain.UserID, from, to time.Time) ([]domain.SourceMatchRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.SourceMatchRecord
	for _, s := range r.Sources {
		if s.UserID != userID || s.Status == domain.SourceStatusDetached {
			continue
		}
		st := s.Parsed.StartTime
		if st.Before(from) || !st.Before(to) {
			continue
		}
		out = append(out, domain.SourceMatchRecord{
			SourceID:          s.ID,
			ActivityID:        s.ActivityID,
			UserID:            s.UserID,
			Provider:          s.Provider,
			SourceWorkerName:  s.SourceWorkerName,
			ExternalAccountID: s.ExternalAccountID,
			ExternalID:        s.ExternalID,
			SportClass:        string(s.Parsed.Type),
			StartUTC:          st,
			DistanceM:         s.Parsed.Summary.DistanceM,
			MovingS:           int64(s.Parsed.MovingDuration.Seconds()),
			ElapsedS:          int64(s.Parsed.ElapsedDuration.Seconds()),
			StartLat:          s.StartLat,
			StartLng:          s.StartLng,
			Status:            s.Status,
		})
	}
	return out, nil
}

// PassTx is a port.TxManager that runs the function inline.
type PassTx struct{}

func (PassTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }

// DefaultSettings is a port.UserSettingsRepo returning the default merge policy.
type DefaultSettings struct{ port.UserSettingsRepo }

func (DefaultSettings) GetMergePolicy(_ context.Context, _ domain.UserID, t domain.ActivityType) (domain.MergePolicy, error) {
	return domain.DefaultMergePolicyFor(t), nil
}

// SourceDenylist is an in-memory port.SourceDenylistRepo.
type SourceDenylist struct {
	mu      sync.Mutex
	Entries []domain.SourceDenylistEntry
}

func (d *SourceDenylist) Add(_ context.Context, e domain.SourceDenylistEntry) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Entries = append(d.Entries, e)
	return nil
}

func (d *SourceDenylist) IsDenied(_ context.Context, userID domain.UserID, provider string, _ *domain.ExternalAccountID, externalID string) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, e := range d.Entries {
		if e.UserID == userID && e.Provider == provider && e.ExternalID == externalID {
			return true, nil
		}
	}
	return false, nil
}

// live returns the user's non-deleted activities, newest first.
func (r *ActivityRepo) live(ctx context.Context, userID domain.UserID) []domain.Activity {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Activity
	for _, a := range r.Activities {
		if readableActivity(ctx, a, userID) {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartTime.After(out[j].StartTime) })
	return out
}

func readableActivity(ctx context.Context, a domain.Activity, userID domain.UserID) bool {
	sport := port.Sport(ctx)
	return a.UserID == userID && a.DeletedAt == nil && (sport == "" || a.Type == sport) &&
		(!port.IsCommunityActivityRead(ctx) || (!a.HiddenByAdmin && !a.ProviderRestricted))
}

// matches applies the filter dimensions the fake supports: type, discipline,
// time range and gear.
func matches(a domain.Activity, f port.ActivityListFilter, ignoreType, ignoreDiscipline bool) bool {
	if !ignoreType && f.Type != "" && string(a.Type) != f.Type {
		return false
	}
	if !ignoreDiscipline && f.Discipline != "" && string(a.Discipline) != f.Discipline {
		return false
	}
	if !f.From.IsZero() && a.StartTime.Before(f.From) {
		return false
	}
	if !f.To.IsZero() && !a.StartTime.Before(f.To) {
		return false
	}
	if f.Year > 0 && a.StartTime.UTC().Year() != f.Year {
		return false
	}
	return matchesGear(a, f.GearIDs)
}

func matchesGear(a domain.Activity, ids []domain.GearID) bool {
	if len(ids) == 0 {
		return true
	}
	if a.GearID == nil {
		return false
	}
	for _, g := range ids {
		if g == *a.GearID {
			return true
		}
	}
	return false
}

func (r *ActivityRepo) ActivityFacets(ctx context.Context, userID domain.UserID, f port.ActivityListFilter) ([]port.ActivityFacet, []port.ActivityFacet, int, error) {
	all := r.live(ctx, userID)
	types, discs := map[string]int{}, map[string]int{}
	for _, a := range all {
		if matches(a, f, true, false) {
			types[string(a.Type)]++
		}
		if matches(a, f, false, true) && a.Discipline != "" {
			discs[string(a.Discipline)]++
		}
	}
	return facetList(types), facetList(discs), len(all), nil
}

func facetList(m map[string]int) []port.ActivityFacet {
	out := make([]port.ActivityFacet, 0, len(m))
	for v, c := range m {
		out = append(out, port.ActivityFacet{Value: v, Count: c})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Value < out[j].Value })
	return out
}

func (r *ActivityRepo) ListActivitiesFiltered(ctx context.Context, userID domain.UserID, f port.ActivityListFilter) ([]domain.Activity, int, error) {
	var hits []domain.Activity
	for _, a := range r.live(ctx, userID) {
		if matches(a, f, false, false) {
			hits = append(hits, a)
		}
	}
	switch f.Sort {
	case "date_asc":
		sort.Slice(hits, func(i, j int) bool { return hits[i].StartTime.Before(hits[j].StartTime) })
	case "distance_desc":
		sort.SliceStable(hits, func(i, j int) bool {
			left, right := hits[i].Summary.DistanceM, hits[j].Summary.DistanceM
			return left != nil && (right == nil || *left > *right)
		})
	case "moving_duration_desc":
		sort.SliceStable(hits, func(i, j int) bool { return hits[i].MovingDuration > hits[j].MovingDuration })
	}
	matched := len(hits)
	if f.Offset > 0 {
		if f.Offset >= len(hits) {
			hits = nil
		} else {
			hits = hits[f.Offset:]
		}
	}
	if f.Limit > 0 && len(hits) > f.Limit {
		hits = hits[:f.Limit]
	}
	return hits, matched, nil
}

func (r *ActivityRepo) ActivityYearStats(ctx context.Context, userID domain.UserID) ([]port.ActivityYearStat, error) {
	years := map[int]*port.ActivityYearStat{}
	for _, a := range r.live(ctx, userID) {
		y := a.StartTime.UTC().Year()
		if years[y] == nil {
			years[y] = &port.ActivityYearStat{Year: y}
		}
		year := years[y]
		year.Count++
		year.DistanceM += domain.Deref(a.Summary.DistanceM)
		year.MovingS += a.MovingDuration.Seconds()
		year.ElevationGainM += domain.Deref(a.Summary.ElevationGainM)
	}
	out := make([]port.ActivityYearStat, 0, len(years))
	for _, y := range years {
		out = append(out, *y)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Year > out[j].Year })
	return out, nil
}

func (r *ActivityRepo) ListMemberActivities(_ context.Context, viewerID, ownerID domain.UserID, limit, offset int) ([]domain.Activity, error) {
	r.mu.Lock()
	var out []domain.Activity
	for _, a := range r.Activities {
		if a.IsDeleted() || ((a.HiddenByAdmin || a.ProviderRestricted) && a.UserID != viewerID) || a.UserID != ownerID {
			continue
		}
		out = append(out, a)
	}
	r.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartTime.Equal(out[j].StartTime) {
			return out[i].ID.String() > out[j].ID.String()
		}
		return out[i].StartTime.After(out[j].StartTime)
	})
	if offset > 0 {
		if offset >= len(out) {
			return nil, nil
		}
		out = out[offset:]
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// ListActivitiesNeedingReview: the fake tracks no review flag, so only
// possible duplicates (suspected pairs across two live activities) are pending.
func (r *ActivityRepo) ListActivitiesNeedingReview(_ context.Context, userID domain.UserID) ([]domain.ActivityReviewItem, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	seen := map[[2]domain.ActivityID]bool{}
	var out []domain.ActivityReviewItem
	for _, c := range r.Constraints {
		sa, sb := r.Sources[c.SourceA], r.Sources[c.SourceB]
		if c.UserID != userID || c.Kind != domain.ConstraintSuspectedDuplicate || sa.ActivityID == sb.ActivityID ||
			sa.Status == domain.SourceStatusDetached || sb.Status == domain.SourceStatusDetached {
			continue
		}
		older, newer := sa.ActivityID, sb.ActivityID
		if older.String() > newer.String() {
			older, newer = newer, older
		}
		n, okN := r.Activities[newer]
		o, okO := r.Activities[older]
		if !okN || !okO || n.DeletedAt != nil || o.DeletedAt != nil || seen[[2]domain.ActivityID{older, newer}] {
			continue
		}
		seen[[2]domain.ActivityID{older, newer}] = true
		out = append(out, domain.ActivityReviewItem{
			ID: n.ID, Title: n.Title, Type: n.Type, StartTime: n.StartTime, MatchConfidence: r.MatchState[n.ID],
			Kind: domain.ReviewKindDuplicate, DuplicateOf: o.ID,
		})
	}
	return out, nil
}

// UserFootprints counts the fake's activities per user.
func (r *ActivityRepo) UserFootprints(_ context.Context, userIDs []domain.UserID) (map[domain.UserID]port.UserFootprint, error) {
	out := map[domain.UserID]port.UserFootprint{}
	for _, uid := range userIDs {
		fp := port.UserFootprint{}
		for _, a := range r.Activities {
			if a.UserID == uid && !a.IsDeleted() {
				fp.Activities++
			}
		}
		out[uid] = fp
	}
	return out, nil
}

// SourceWorkerGroups groups the fake's active sources by worker name.
func (r *ActivityRepo) SourceWorkerGroups(context.Context) ([]port.SourceWorkerGroup, error) {
	by := map[string]*port.SourceWorkerGroup{}
	for _, s := range r.Sources {
		if s.Status != domain.SourceStatusActive {
			continue
		}
		g, ok := by[s.SourceWorkerName]
		if !ok {
			g = &port.SourceWorkerGroup{WorkerName: s.SourceWorkerName}
			by[s.SourceWorkerName] = g
		}
		g.Sources++
	}
	out := []port.SourceWorkerGroup{}
	for _, g := range by {
		out = append(out, *g)
	}
	return out, nil
}

func (r *ActivityRepo) CyclingWeeks(ctx context.Context, userID domain.UserID, start, end time.Time) ([]port.CyclingWeek, error) {
	distances := map[int]float64{}
	for _, a := range r.live(ctx, userID) {
		if a.Type == domain.ActivityTypeRide && !a.StartTime.Before(start) && a.StartTime.Before(end) && a.Summary.DistanceM != nil {
			distances[int(a.StartTime.Sub(start)/(7*24*time.Hour))] += *a.Summary.DistanceM
		}
	}
	weeks := make([]port.CyclingWeek, 0, len(distances))
	for i, distance := range distances {
		weeks = append(weeks, port.CyclingWeek{Start: start.AddDate(0, 0, 7*i), DistanceM: distance})
	}
	return weeks, nil
}

func (r *ActivityRepo) ActivitySportTotals(ctx context.Context, userID domain.UserID, filter port.ActivityListFilter) ([]port.ActivitySportTotals, error) {
	type sport struct {
		port.ActivitySportTotals
		pairedDistance, pairedTime float64
	}
	bySport := map[domain.ActivityType]sport{}
	for _, a := range r.live(ctx, userID) {
		if !matches(a, filter, false, false) {
			continue
		}
		s := bySport[a.Type]
		s.Type = a.Type
		s.Count++
		s.MovingS += a.MovingDuration.Seconds()
		if a.Summary.DistanceM != nil {
			s.DistanceM += *a.Summary.DistanceM
			if speed := domain.ActivityAverageSpeed(a.Summary.DistanceM, a.MovingDuration); speed != nil && a.MovingDuration <= a.ElapsedDuration {
				s.pairedDistance += *a.Summary.DistanceM
				s.pairedTime += a.MovingDuration.Seconds()
			}
		}
		bySport[a.Type] = s
	}
	totals := make([]port.ActivitySportTotals, 0, len(bySport))
	for _, s := range bySport {
		if s.pairedTime > 0 {
			speed := 3.6 * s.pairedDistance / s.pairedTime
			s.SpeedKmh = &speed
		}
		totals = append(totals, s.ActivitySportTotals)
	}
	return totals, nil
}

func (r *ActivityRepo) TrainingStressDays(ctx context.Context, userID domain.UserID, end time.Time) ([]port.TrainingStressDay, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	days := make(map[string]port.TrainingStressDay)
	for _, a := range r.Activities {
		if a.UserID != userID || a.Type != domain.ActivityTypeRide || a.IsDeleted() || !a.StartTime.Before(end) ||
			(port.IsCommunityActivityRead(ctx) && (a.HiddenByAdmin || a.ProviderRestricted)) {
			continue
		}
		date := a.StartTime.UTC().Format(time.DateOnly)
		day := days[date]
		day.Date = date
		valid := domain.ValidTrainingStress(a.Summary.TSS)
		if valid {
			day.TSS += *a.Summary.TSS
		}
		winner, _ := a.MergeProvenance.Winner(domain.FieldGroupTrainingLoad)
		src := r.Sources[winner]
		switch {
		case !valid:
			day.Missing++
		case src.ActivityID == a.ID && src.Status != domain.SourceStatusDetached &&
			(src.Provider != "strava" || a.ProviderRestricted) &&
			domain.ValidTrainingStress(src.Parsed.Summary.TSS) && *src.Parsed.Summary.TSS == *a.Summary.TSS:
			day.Imported++
		case domain.HasTrainingStressSensor(a.Summary):
			day.SensorEstimate++
		default:
			day.DurationEstimate++
		}
		days[date] = day
	}
	out := make([]port.TrainingStressDay, 0, len(days))
	for _, day := range days {
		out = append(out, day)
	}
	slices.SortFunc(out, func(a, b port.TrainingStressDay) int { return strings.Compare(a.Date, b.Date) })
	return out, nil
}
