package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/port"
)

func (r *ActivityRepo) RunningTrends(ctx context.Context, userID domain.UserID, filter port.ActivityListFilter) ([]port.RunningPeriod, error) {
	filter.Type = string(domain.ActivityTypeRun)
	conds, args := activityFilterConds(userID, filter, "")
	where := strings.Join(conds, " AND ") + communityReadSQL(ctx, "")
	args = append(args, domain.RunningMaxSpeedMps)
	maxSpeed := fmt.Sprintf("$%d", len(args))
	rows, err := dbtx(ctx, r.pool).Query(ctx, `
		WITH runs AS MATERIALIZED (
			SELECT start_time AT TIME ZONE 'UTC' AS started, distance_m, moving_duration_s,
				(distance_m > 0 AND distance_m < 'Infinity'::float8
				 AND moving_duration_s > 0 AND moving_duration_s <= elapsed_duration_s
				 AND distance_m / NULLIF(moving_duration_s, 0) <= `+maxSpeed+`) AS pace_eligible
			FROM activities WHERE `+where+`
		), totals AS (
			SELECT period, date_trunc(period, started) AS start, count(*) AS runs,
				COALESCE(sum(distance_m) FILTER (WHERE distance_m >= 0 AND distance_m < 'Infinity'::float8), 0) AS distance_m,
				sum(distance_m) FILTER (WHERE pace_eligible) AS paired_distance,
				sum(moving_duration_s) FILTER (WHERE pace_eligible) AS paired_seconds
			FROM runs CROSS JOIN (VALUES ('week'), ('month'), ('year')) scope(period)
			GROUP BY period, 2
		), ranked AS (
			SELECT *, row_number() OVER (PARTITION BY period ORDER BY start DESC) AS recency FROM totals
		)
		SELECT period, to_char(start, 'YYYY-MM-DD'), runs, distance_m, paired_distance, paired_seconds
		FROM ranked WHERE recency <= 12 ORDER BY period, start DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("query running trends: %w", err)
	}
	return pgCollectRows(rows, func(row rowScanner) (port.RunningPeriod, error) {
		var out port.RunningPeriod
		var distance, seconds *float64
		err := row.Scan(&out.Period, &out.Start, &out.Count, &out.DistanceM, &distance, &seconds)
		if err == nil && distance != nil && seconds != nil {
			out.AvgPaceS = domain.RunningPace(*distance, *seconds)
		}
		return out, err
	}, "scan running period", "iterate running periods")
}
