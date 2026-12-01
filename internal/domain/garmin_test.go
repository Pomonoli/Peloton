package domain

import "testing"

func TestGarminActivityTypeRoadCycling(t *testing.T) {
	for _, native := range []string{"road_biking", "road_cycling"} {
		if got := GarminActivityType(native); got != ActivityTypeRide {
			t.Errorf("GarminActivityType(%q) = %q, want %q", native, got, ActivityTypeRide)
		}
	}
}
