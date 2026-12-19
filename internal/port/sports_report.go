package port

import (
	"context"
	"github.com/opencairn-org/cairn-core/internal/domain"
	"time"
)

type SportsFilter struct {
	Sport         domain.ActivityType
	From, Until   *time.Time
	Activity      *domain.ActivityID
	Limit, Offset int
}

type SportsReports interface {
	OwnReport(context.Context, domain.UserID, string, SportsFilter) ([]map[string]any, error)
	OwnStress(context.Context, domain.UserID, domain.ActivityType, time.Time) ([]TrainingStressDay, error)
}
