package port

import (
	"context"

	"github.com/opencairn-org/cairn-core/internal/domain"
)

type RunningPeriod struct {
	Period    string   `json:"period"`
	Start     string   `json:"start"`
	Count     int      `json:"count"`
	DistanceM float64  `json:"distance_m"`
	AvgPaceS  *float64 `json:"average_pace_s_per_km"`
}

type RunningTrendsReader interface {
	RunningTrends(ctx context.Context, userID domain.UserID, filter ActivityListFilter) ([]RunningPeriod, error)
}
