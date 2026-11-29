package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"

	"github.com/opencairn-org/cairn-core/internal/adapter/secondary/postgres"
	s3adapter "github.com/opencairn-org/cairn-core/internal/adapter/secondary/s3"
	"github.com/opencairn-org/cairn-core/internal/config"
	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/port"
	"github.com/opencairn-org/cairn-core/internal/usecase/activity"
	"github.com/opencairn-org/cairn-core/internal/usecase/besteffort"
	"github.com/opencairn-org/cairn-core/internal/usecase/segment"
	"github.com/opencairn-org/cairn-core/internal/usecase/segmentrank"
	"github.com/opencairn-org/cairn-core/internal/usecase/trainingload"
)

func newRecordsCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "records", Short: "Maintain personal records"}
	cmd.AddCommand(&cobra.Command{
		Use:   "backfill-cycling-distances",
		Short: "Compute missing 20 km and 50 km records from historical cycling recordings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withPool(cmd.Context(), func(ctx context.Context, pool *pgxpool.Pool) error {
				records := postgres.NewBestEffortRepo(pool)
				compute := besteffort.NewComputeBestEffortsForSource(
					postgres.NewActivityRepo(pool), postgres.NewStreamRepo(pool), records, postgres.NewTxManager(pool), nil, nil,
				)
				count, err := compute.BackfillCyclingDistances(ctx, records)
				cmd.Printf("Processed %d cycling recordings\n", count)
				return err
			})
		},
	})
	for _, mode := range []struct {
		name, help  string
		cyclingOnly bool
	}{
		{"recompute", "Recover archived streams and rebuild historical records and cycling segments for all riders", false},
		{"recompute-cycling", "Rebuild cycling best efforts, speed statistics and segment efforts for all riders", true},
	} {
		cmd.AddCommand(&cobra.Command{
			Use:   mode.name,
			Short: mode.help,
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				cfg, err := config.Load()
				if err != nil {
					return err
				}
				var blobs port.BlobStore
				if !cfg.Storage.Disabled() && cfg.Storage.Configured() {
					blobs, err = s3adapter.New(cfg.Storage)
					if err != nil {
						return err
					}
				}
				return withPool(cmd.Context(), func(ctx context.Context, pool *pgxpool.Pool) error {
					result, err := recomputeHistoricalRecords(ctx, pool, blobs, mode.cyclingOnly)
					cmd.Printf("Recomputed %d activities, recovered %d archived streams, rematched %d cycling recordings, and repaired %d training stress scores\n",
						result.activities, result.restored, result.rematched, result.stressRepaired)
					return err
				})
			},
		})
	}
	return cmd
}

type recordRebuildResult struct {
	activities, restored, rematched, stressRepaired int
}

type recordRebuilder struct {
	activities *postgres.ActivityRepo
	streams    *postgres.StreamRepo
	overrides  *postgres.ClassificationOverrideRepo
	gear       *postgres.GearRepo
	tx         *postgres.TxManager
	stress     *activity.RecomputeActivityFromSources
	load       *trainingload.ComputeTrainingLoadForUser
	records    *postgres.BestEffortRepo
	compute    *besteffort.ComputeBestEffortsForSource
	matcher    *segment.MatchSegmentsForActivity
	blobs      port.BlobStore

	riders   map[domain.UserID]bool
	failures []error
	result   recordRebuildResult
}

func newRecordRebuilder(pool *pgxpool.Pool, blobs port.BlobStore) *recordRebuilder {
	activities := postgres.NewActivityRepo(pool)
	streams := postgres.NewStreamRepo(pool)
	tx := postgres.NewTxManager(pool)
	records := postgres.NewBestEffortRepo(pool)
	segments := postgres.NewSegmentRepo(pool)
	compute := besteffort.NewComputeBestEffortsForSource(activities, streams, records, tx, nil, nil)
	compute.Customs = postgres.NewCustomBestEffortRepo(pool)
	matcher := segment.NewMatchSegmentsForActivity(activities, streams, segments, tx,
		segmentrank.NewComputeSegmentRanks(segments, tx), nil, nil, domain.MatchTolerances{}, nil)
	return &recordRebuilder{
		activities: activities, streams: streams, tx: tx, records: records, compute: compute, matcher: matcher, blobs: blobs,
		overrides: postgres.NewClassificationOverrideRepo(pool), gear: postgres.NewGearRepo(pool),
		stress: historicalStressRepair(pool, activities, tx),
		load:   trainingload.NewComputeTrainingLoadForUser(activities, postgres.NewMetricRepo(pool), tx, nil, nil),
		riders: make(map[domain.UserID]bool),
	}
}

func recomputeHistoricalRecords(ctx context.Context, pool *pgxpool.Pool, blobs port.BlobStore, cyclingOnly bool) (recordRebuildResult, error) {
	rebuild := newRecordRebuilder(pool, blobs)
	store := postgres.NewMaintenanceRepo(pool)
	list := store.ListCyclingActivityIDs
	if !cyclingOnly {
		list = func(ctx context.Context, after domain.ActivityID, limit int) ([]domain.ActivityID, error) {
			return store.ListActivityIDs(ctx, nil, after, limit)
		}
	}
	const pageSize = 100
	var after domain.ActivityID
	for {
		ids, err := list(ctx, after, pageSize)
		if err != nil {
			return rebuild.result, errors.Join(append(rebuild.failures, err)...)
		}
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return rebuild.result, errors.Join(append(rebuild.failures, err)...)
			}
			rebuild.rebuildActivity(ctx, id)
		}
		if len(ids) < pageSize {
			err := rebuild.finish(ctx)
			return rebuild.result, err
		}
		after = ids[len(ids)-1]
	}
}

type rebuiltActivity struct {
	owner              domain.UserID
	recovered, rematch []domain.SourceID
	repaired           bool
}

func (r *recordRebuilder) rebuildActivity(ctx context.Context, id domain.ActivityID) {
	var outcome rebuiltActivity
	err := r.tx.InTx(ctx, func(ctx context.Context) error {
		return r.rebuildActivityInTx(ctx, id, &outcome)
	})
	if err != nil {
		r.failures = append(r.failures, fmt.Errorf("recompute activity %s: %w", id, err))
		return
	}
	r.result.activities++
	if outcome.owner != (domain.UserID{}) {
		r.riders[outcome.owner] = true
	}
	if outcome.repaired {
		r.result.stressRepaired++
	}
	for _, source := range outcome.recovered {
		r.result.restored++
		if err := r.streams.RefreshAggregates(ctx, source); err != nil {
			r.failures = append(r.failures, err)
		}
	}
	for _, source := range outcome.rematch {
		if _, err := r.matcher.Execute(ctx, segment.Input{ActivitySourceID: source}); err != nil {
			r.failures = append(r.failures, err)
			continue
		}
		r.result.rematched++
	}
}

func (r *recordRebuilder) rebuildActivityInTx(ctx context.Context, id domain.ActivityID, outcome *rebuiltActivity) error {
	act, err := r.activities.GetActivity(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := r.tx.LockUser(ctx, act.UserID); err != nil {
		return err
	}
	act, err = r.activities.GetActivity(ctx, id)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && act.IsDeleted()) {
		return nil
	}
	if err != nil {
		return err
	}
	outcome.owner = act.UserID
	sources, err := r.activities.ListSourcesForActivity(ctx, id)
	if err != nil {
		return err
	}
	for _, src := range sources {
		if err := r.rebuildSource(ctx, &act, src, outcome); err != nil {
			return err
		}
	}
	if _, err := activity.RefreshCyclingSummary(ctx, r.activities, r.streams, r.activities, r.overrides, id); err != nil {
		return err
	}
	repair, err := r.stress.RepairTrainingStress(ctx, r.activities, id)
	outcome.repaired = repair.Changed
	return err
}

func (r *recordRebuilder) rebuildSource(ctx context.Context, act *domain.Activity, src domain.ActivitySource, outcome *rebuiltActivity) error {
	if src.Status == domain.SourceStatusDetached {
		return nil
	}
	if r.blobs != nil && src.RawBlobID != "" {
		skip, err := r.recoverSource(ctx, act, src, outcome)
		if err != nil || skip {
			return err
		}
	}
	if err := r.compute.Recalculate(ctx, src.ID); err != nil {
		return err
	}
	if act.Type != domain.ActivityTypeRide && act.Type != domain.ActivityTypeRun {
		return nil
	}
	_, _, gps, err := r.streams.FirstGeoPoint(ctx, src.ID)
	if err == nil && gps {
		outcome.rematch = append(outcome.rematch, src.ID)
	}
	return err
}

func (r *recordRebuilder) recoverSource(ctx context.Context, act *domain.Activity, src domain.ActivitySource, outcome *rebuiltActivity) (skip bool, err error) {
	if err := r.records.LockBestEffortSource(ctx, src.ID); err != nil {
		return false, err
	}
	restored, err := restoreRecordStream(ctx, r.blobs, r.streams, src)
	if err != nil {
		r.failures = append(r.failures, err)
		return true, nil
	}
	if !restored {
		return false, nil
	}
	outcome.recovered = append(outcome.recovered, src.ID)
	if !src.Parsed.HasStream {
		src.Parsed.HasStream = true
		if err := r.activities.SaveSource(ctx, src); err != nil {
			return false, err
		}
	}
	if act.PrimaryStreamSourceID == nil {
		act.PrimaryStreamSourceID = &src.ID
		return false, r.activities.SaveActivity(ctx, *act)
	}
	return false, nil
}

func (r *recordRebuilder) finish(ctx context.Context) error {
	for rider := range r.riders {
		if _, err := r.load.Rebuild(ctx, rider); err != nil {
			r.failures = append(r.failures, fmt.Errorf("rebuild training load for %s: %w", rider, err))
		}
	}
	if err := r.records.DeleteDetachedCyclingEfforts(ctx); err != nil {
		r.failures = append(r.failures, err)
	}
	owners, err := r.gear.ListUserIDsWithGear(ctx)
	if err != nil {
		return errors.Join(append(r.failures, err)...)
	}
	for _, owner := range owners {
		if err := r.gear.RecomputeTotalsForUser(ctx, owner); err != nil {
			r.failures = append(r.failures, fmt.Errorf("rebuild gear totals for %s: %w", owner, err))
		}
	}
	return errors.Join(r.failures...)
}
