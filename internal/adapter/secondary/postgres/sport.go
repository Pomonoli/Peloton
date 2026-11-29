package postgres

import (
	"context"
	"fmt"

	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/port"
)

// sportReadSQL is safe to compose with existing optional filters. The column
// comes from the query and the sport predicate uses fixed SQL literals.
func sportReadSQL(ctx context.Context, column string) string {
	switch port.Sport(ctx) {
	case domain.ActivityTypeRide:
		return " AND " + column + " = 'ride'"
	case domain.ActivityTypeRun:
		return " AND " + column + " = 'run'"
	}
	return ""
}

// runningPaceEligibleSQL mirrors domain.RunningAverageSpeed for SQL
// aggregation, filtering and comparisons of whole activities.
func runningPaceEligibleSQL(prefix string) string {
	return fmt.Sprintf(`%[1]sdistance_m > 0 AND %[1]sdistance_m < 'Infinity'::float8
		AND %[1]smoving_duration_s > 0 AND %[1]smoving_duration_s <= %[1]selapsed_duration_s
		AND %[1]sdistance_m / NULLIF(%[1]smoving_duration_s, 0) <= %[2]g`, prefix, domain.RunningMaxSpeedMps)
}
