package match

import (
	"testing"
	"time"

	"github.com/opencairn-org/cairn-core/internal/domain"
)

func pairedGarminRides() (Record, Record) {
	start := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	a := Record{ID: "edge", Pool: "garmin-connect", SourceFeatures: SourceFeatures{
		Provider: "garmin", SportClass: "ride", StartUTC: start,
		DistanceM: 16000, MovingS: 2400, ElapsedS: 3000,
	}}
	b := a
	b.ID, b.StartUTC, b.DistanceM, b.MovingS, b.ElapsedS = "watch", start.Add(6*time.Second), 16150, 2420, 4000
	makeRoute := func(from time.Time, elapsed, step int) TimedRideRoute {
		var samples []domain.StreamSample
		for i := 0; i <= elapsed; i += step {
			at := from.Add(time.Duration(i) * time.Second)
			seconds := min(at.Sub(start).Seconds(), 3000)
			lat, lon := 51.1+seconds*0.00005, 4.1
			samples = append(samples, domain.StreamSample{Timestamp: at, Latitude: &lat, Longitude: &lon})
		}
		return TimedRideRouteFromStream(samples)
	}
	a.GarminRoute, b.GarminRoute = makeRoute(start, 3000, 1), makeRoute(b.StartUTC, 4000, 5)
	return a, b
}

func TestSameGarminRide_AutoMerge(t *testing.T) {
	a, b := pairedGarminRides()
	got := ClusterBucket([]Record{a, b}, Constraints{}, DefaultOptions())
	if len(got.Clusters) != 1 || got.Clusters[0].Confidence != BandHigh || len(got.Conflicts) != 0 {
		t.Fatalf("expected one high-confidence activity: %+v", got)
	}
}

func TestSameGarminRide_KeepSeparate(t *testing.T) {
	for _, name := range []string{"no GPS", "different track", "later ride", "different sport", "different distance", "manual split"} {
		t.Run(name, func(t *testing.T) {
			a, b := pairedGarminRides()
			var c Constraints
			switch name {
			case "no GPS":
				b.GarminRoute = nil
			case "different track":
				for i := range b.GarminRoute {
					lon := *b.GarminRoute[i].Longitude + 0.02
					b.GarminRoute[i].Longitude = &lon
				}
			case "later ride":
				b.StartUTC = b.StartUTC.Add(time.Hour)
			case "different sport":
				b.SportClass = "run"
			case "different distance":
				b.DistanceM *= 1.15
			case "manual split":
				c.CannotLink = [][2]string{{a.ID, b.ID}}
			}
			got := ClusterBucket([]Record{a, b}, c, DefaultOptions())
			if len(got.Clusters) != 2 {
				t.Fatalf("expected two separate activities: %+v", got)
			}
		})
	}
}
