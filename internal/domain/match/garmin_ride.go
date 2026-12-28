package match

import (
	"math"
	"sort"
	"time"

	"github.com/opencairn-org/cairn-core/internal/domain"
)

// TimedRideRoute retains actual recording times: a watch can continue recording
// long after a bike computer stops, so relative elapsed-time checkpoints are
// unreliable for this pair.
type TimedRideRoute []domain.StreamSample

func TimedRideRouteFromStream(samples []domain.StreamSample) TimedRideRoute {
	route := make(TimedRideRoute, 0, len(samples))
	for _, sample := range samples {
		if sample.Latitude != nil && sample.Longitude != nil && !sample.Timestamp.IsZero() {
			route = append(route, sample)
		}
	}
	sort.SliceStable(route, func(i, j int) bool { return route[i].Timestamp.Before(route[j].Timestamp) })
	return route
}

// SameGarminRideCandidate is a conservative scalar gate before loading tracks.
// Matching remains owner-scoped in the use case. No GPS means no auto-merge.
func SameGarminRideCandidate(a, b Record) bool {
	ga, _ := sportGroup(a.SportClass)
	gb, _ := sportGroup(b.SportClass)
	if a.Provider != "garmin" || b.Provider != "garmin" || a.identity() != b.identity() ||
		ga != "ride" || gb != "ride" || a.StartUTC.IsZero() || b.StartUTC.IsZero() ||
		a.StartUTC.Sub(b.StartUTC).Abs() > 30*time.Second {
		return false
	}
	if min(a.DistanceM, b.DistanceM) < 1000 || min(a.MovingS, b.MovingS) < 120 ||
		min(a.ElapsedS, b.ElapsedS) <= 0 {
		return false
	}
	return math.Abs(a.DistanceM-b.DistanceM) <= 0.03*max(a.DistanceM, b.DistanceM) &&
		float64(min(a.MovingS, b.MovingS)) >= 0.9*float64(max(a.MovingS, b.MovingS)) &&
		float64(min(a.ElapsedS, b.ElapsedS)) >= 0.7*float64(max(a.ElapsedS, b.ElapsedS))
}

func sameGarminRideMatch(a, b Record) bool {
	if !SameGarminRideCandidate(a, b) || len(a.GarminRoute) < 10 || len(b.GarminRoute) < 10 {
		return false
	}
	start := a.StartUTC
	if b.StartUTC.After(start) {
		start = b.StartUTC
	}
	end := a.StartUTC.Add(time.Duration(a.ElapsedS) * time.Second)
	if other := b.StartUTC.Add(time.Duration(b.ElapsedS) * time.Second); other.Before(end) {
		end = other
	}
	if !end.After(start) {
		return false
	}
	// Compare actual UTC times across the overlapping recording interval. Require
	// at least 8 of 12 checkpoints to have data and >= 90% of these to agree.
	valid, matches := 0, 0
	for i := 1; i <= 12; i++ {
		at := start.Add(end.Sub(start) * time.Duration(i) / 13)
		p, ok := nearestGarminPoint(a.GarminRoute, at)
		q, ok2 := nearestGarminPoint(b.GarminRoute, at)
		if !ok || !ok2 {
			continue
		}
		valid++
		if haversineMeters(*p.Latitude, *p.Longitude, *q.Latitude, *q.Longitude) <= 120 {
			matches++
		}
	}
	return valid >= 8 && matches*10 >= valid*9
}

func nearestGarminPoint(route TimedRideRoute, at time.Time) (domain.StreamSample, bool) {
	i := sort.Search(len(route), func(i int) bool { return !route[i].Timestamp.Before(at) })
	if i == len(route) || (i > 0 && at.Sub(route[i-1].Timestamp) < route[i].Timestamp.Sub(at)) {
		i--
	}
	if i < 0 || route[i].Timestamp.Sub(at).Abs() > 15*time.Second {
		return domain.StreamSample{}, false
	}
	return route[i], true
}

// Every pair sharing the same import pool must pass the strict Garmin check;
// a cross-provider bridge must never indirectly bypass the duplicate guard.
func garminPoolCompatible(left, right []string, records map[string]Record) bool {
	for _, a := range left {
		for _, b := range right {
			ra, rb := records[a], records[b]
			if ra.identity() == rb.identity() && !sameGarminRideMatch(ra, rb) {
				return false
			}
		}
	}
	return true
}
