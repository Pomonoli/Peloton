package postgres

import (
	"context"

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
