package postgres

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/domain/heatmap"
	"github.com/opencairn-org/cairn-core/internal/port"
)

type PerformanceHeatmapRepo struct{ pool *pgxpool.Pool }

func NewPerformanceHeatmapRepo(pool *pgxpool.Pool) *PerformanceHeatmapRepo {
	return &PerformanceHeatmapRepo{pool: pool}
}

// Bump the prefix when the bin format or aggregation changes.
const heatmapSignatureSQL = `md5((CASE WHEN a.type = 'run' THEN 'v3:run:' ELSE 'v3:' END) || p.id::text || ':' ||
	string_agg(src.id::text || ':' || src.heatmap_revision::text || ':' ||
		COALESCE(src.parsed->>'power_recorded', ''), ',' ORDER BY src.id))`

const heatmapPrimarySQL = `
	JOIN activity_sources p ON p.id = a.primary_stream_source_id
		AND p.activity_id = a.id AND p.status <> 'detached' AND p.provider <> 'derived'
		AND (p.provider <> 'strava' OR a.provider_restricted)`

const heatmapSourcesSQL = ` FROM activities a ` + heatmapPrimarySQL + `
	JOIN activity_sources src ON src.activity_id = a.id
		AND ` + canonicalPerformanceSourceSQL + ` AND src.provider <> 'derived'
		AND (src.id = p.id OR src.parsed @> '{"has_stream":true}')`

func (r *PerformanceHeatmapRepo) HeatmapActivities(ctx context.Context, member domain.UserID, filter port.ActivityListFilter) ([]port.HeatmapActivity, error) {
	conditions, args := activityFilterConds(member, filter, "")
	rows, err := dbtx(ctx, r.pool).Query(ctx, `
		WITH filtered AS (
			SELECT id FROM activities WHERE `+strings.Join(conditions, " AND ")+communityReadSQL(ctx, "")+`
		), candidates AS (
			SELECT a.id, p.id AS primary_id, array_agg(src.id ORDER BY src.id) AS sources,
				`+heatmapSignatureSQL+` AS signature
			`+heatmapSourcesSQL+`
			JOIN filtered f ON f.id = a.id
			GROUP BY a.id,p.id
		)
		SELECT f.id, c.primary_id, c.sources, COALESCE(c.signature, ''), h.activity_id IS NOT NULL, COALESCE(h.has_track, false)
		FROM filtered f
		LEFT JOIN candidates c ON c.id=f.id
		LEFT JOIN performance_heatmap_cache h ON h.activity_id=f.id AND h.signature=c.signature
		ORDER BY f.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list heatmap activities: %w", err)
	}
	return pgCollectRows(rows, func(row rowScanner) (port.HeatmapActivity, error) {
		var out port.HeatmapActivity
		var id uuid.UUID
		var primary *uuid.UUID
		var sources []uuid.UUID
		err := row.Scan(&id, &primary, &sources, &out.Version, &out.Ready, &out.WithTrack)
		out.ID = domain.ActivityID(id)
		if primary != nil {
			out.Primary = domain.SourceID(*primary)
		}
		for _, sid := range sources {
			out.Sources = append(out.Sources, domain.SourceID(sid))
		}
		return out, err
	}, "scan heatmap activity", "iterate heatmap activities")
}

// HeatmapContributors uses the same cached bins, source signatures and
// privacy masking as the rendered map. Only the indexed tile for the cell
// is read, and each per-activity payload has at most one entry for the key.
func (r *PerformanceHeatmapRepo) HeatmapContributors(ctx context.Context, member domain.UserID, filter port.ActivityListFilter, cell port.HeatmapCell) ([]port.HeatmapContribution, error) {
	if port.IsCommunityActivityRead(ctx) {
		zones, err := NewVisibilityRepo(r.pool).ListPrivacyZones(ctx, member)
		if err != nil || cell.Key.IntersectsPrivacyZone(cell.Level, zones) {
			return nil, err
		}
	}
	tile := cell.Key.Tile(cell.Level)
	conditions, args := activityFilterConds(member, filter, "")
	tileArgs := fmt.Sprintf("t.level=$%d AND t.tile_x=$%d AND t.tile_y=$%d", len(args)+1, len(args)+2, len(args)+3)
	args = append(args, int(cell.Level), tile.X, tile.Y)
	rows, err := dbtx(ctx, r.pool).Query(ctx, `
		WITH matching AS (
			SELECT id FROM activities WHERE `+strings.Join(conditions, " AND ")+communityReadSQL(ctx, "")+`
		), candidates AS MATERIALIZED (
			SELECT a.id, `+heatmapSignatureSQL+` AS signature
			`+heatmapSourcesSQL+`
			JOIN matching f ON f.id=a.id
			JOIN performance_heatmap_tiles t ON t.activity_id=a.id AND `+tileArgs+`
			GROUP BY a.id,p.id
		)
		SELECT t.activity_id, t.bins
		FROM candidates c
		JOIN performance_heatmap_cache h ON h.activity_id=c.id AND h.signature=c.signature AND h.has_track
		JOIN performance_heatmap_tiles t ON t.activity_id=c.id AND `+tileArgs, args...)
	if err != nil {
		return nil, fmt.Errorf("query heatmap contributors: %w", err)
	}
	defer rows.Close()
	var out []port.HeatmapContribution
	for rows.Next() {
		var id uuid.UUID
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		passages, err := heatmapTilePassages(raw, cell.Key)
		if err != nil {
			return nil, err
		}
		if passages > 0 {
			out = append(out, port.HeatmapContribution{Activity: domain.ActivityID(id), Passages: passages})
		}
	}
	return out, rows.Err()
}

func heatmapTilePassages(raw []byte, key heatmap.Key) (uint32, error) {
	if len(raw)%heatmapBinSize != 0 {
		return 0, fmt.Errorf("invalid heatmap tile length")
	}
	// The cache writes heatmap.Ordered bins, in axis/along/across order.
	// Search the encoded keys (two int32s and one byte) without unpacking
	// the aggregate statistics for the rest of the tile.
	lo, hi := 0, len(raw)/heatmapBinSize
	for lo < hi {
		mid := lo + (hi-lo)/2
		b := raw[mid*heatmapBinSize:]
		var entry struct {
			Key      heatmap.Key
			Passages uint32
		}
		if _, err := binary.Decode(b, binary.LittleEndian, &entry); err != nil {
			return 0, err
		}
		order := cmp.Or(cmp.Compare(entry.Key.Axis, key.Axis),
			cmp.Compare(entry.Key.Along, key.Along), cmp.Compare(entry.Key.Across, key.Across))
		switch {
		case order < 0:
			lo = mid + 1
		case order > 0:
			hi = mid
		default:
			return entry.Passages, nil
		}
	}
	return 0, nil
}

func (r *PerformanceHeatmapRepo) HeatmapResultActivities(ctx context.Context, viewer domain.UserID, ids []domain.ActivityID, sort string, limit, offset int) ([]domain.Activity, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	activityIDs := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		activityIDs = append(activityIDs, id.UUID())
	}
	rows, err := dbtx(ctx, r.pool).Query(ctx, `SELECT `+activityColumns+`
		FROM activities a WHERE a.id=ANY($2) AND `+communityActivitySQL+sportReadSQL(ctx, "a.type")+`
		ORDER BY `+activitySortSQL(sort)+`, id DESC LIMIT $3 OFFSET $4`, viewer.UUID(), activityIDs, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("query heatmap activities: %w", err)
	}
	defer rows.Close()
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Activity, error) {
		return scanActivityRow(row)
	})
}

func (r *PerformanceHeatmapRepo) HeatmapSamples(ctx context.Context, source domain.SourceID, gps bool) ([]domain.StreamSample, error) {
	fields := "NULL::float8, NULL::float8, NULL::float8, NULL::float8, NULL::float8, NULL::real"
	if gps {
		fields = "st.latitude, st.longitude, st.altitude_m, st.distance_m, st.speed_mps, st.grade"
	}
	rows, err := dbtx(ctx, r.pool).Query(ctx, `SELECT st.ts, COALESCE(st.recording_index, 0), `+fields+`, st.heart_rate_bpm,
		CASE WHEN `+measuredPowerSQL+` THEN st.power_w END, st.cadence
		FROM activity_sources src JOIN activity_streams st ON st.activity_source_id=src.id
		WHERE src.id=$1 AND src.status <> 'detached' ORDER BY st.ts`, source.UUID())
	if err != nil {
		return nil, fmt.Errorf("read heatmap samples: %w", err)
	}
	return pgCollectRows(rows, func(row rowScanner) (domain.StreamSample, error) {
		var sample domain.StreamSample
		err := row.Scan(&sample.Timestamp, &sample.RecordingIndex, &sample.Latitude, &sample.Longitude, &sample.AltitudeM, &sample.DistanceM, &sample.SpeedMps, &sample.Grade,
			&sample.HeartRateBpm, &sample.PowerW, &sample.Cadence)
		return sample, err
	}, "scan heatmap sample", "iterate heatmap samples")
}

type heatmapTileKey struct {
	level heatmap.Level
	tile  heatmap.Tile
}

func (r *PerformanceHeatmapRepo) SaveHeatmapBins(ctx context.Context, activity port.HeatmapActivity, bins [3][]heatmap.Bin) error {
	tiles := make(map[heatmapTileKey][]heatmap.Bin)
	for level, group := range bins {
		for _, bin := range group {
			key := heatmapTileKey{heatmap.Level(level), bin.Key.Tile(heatmap.Level(level))}
			tiles[key] = append(tiles[key], bin)
		}
	}
	return NewTxManager(r.pool).InTx(ctx, func(ctx context.Context) error {
		tx, _ := txFromCtx(ctx)
		current, err := lockedHeatmapSignature(ctx, tx, activity.ID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && current != activity.Version) {
			// The use case checks readiness again after the batch.
			return nil
		}
		if err != nil {
			return err
		}
		id := activity.ID.UUID()
		changed, err := updateHeatmapCache(ctx, tx, id, current, len(tiles) > 0)
		if err != nil || !changed {
			return err
		}
		return writeHeatmapTiles(ctx, tx, id, tiles)
	})
}

func lockedHeatmapSignature(ctx context.Context, tx pgx.Tx, activityID domain.ActivityID) (string, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM activities WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, activityID.UUID()).Scan(&id)
	if err != nil {
		return "", err
	}
	var current string
	err = tx.QueryRow(ctx, `SELECT `+heatmapSignatureSQL+heatmapSourcesSQL+` WHERE a.id=$1 GROUP BY a.id,p.id`, id).Scan(&current)
	return current, err
}

func updateHeatmapCache(ctx context.Context, tx pgx.Tx, id uuid.UUID, current string, hasTrack bool) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO performance_heatmap_cache(activity_id,signature,has_track) VALUES ($1,$2,$3)
		ON CONFLICT (activity_id) DO UPDATE SET signature=EXCLUDED.signature,has_track=EXCLUDED.has_track
		WHERE performance_heatmap_cache.signature <> EXCLUDED.signature`, id, current, hasTrack)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() > 0 {
		return true, nil
	}
	// A concurrent request can already have cached this version.
	var ready bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM performance_heatmap_cache
		WHERE activity_id=$1 AND signature=$2)`, id, current).Scan(&ready)
	if err != nil {
		return false, err
	}
	if !ready {
		return false, fmt.Errorf("heatmap cache write skipped for activity %s", id)
	}
	return false, nil
}

func writeHeatmapTiles(ctx context.Context, tx pgx.Tx, id uuid.UUID, tiles map[heatmapTileKey][]heatmap.Bin) error {
	if _, err := tx.Exec(ctx, `DELETE FROM performance_heatmap_tiles WHERE activity_id=$1`, id); err != nil {
		return err
	}
	rows := make([][]any, 0, len(tiles))
	for key, group := range tiles {
		payload, err := binary.Append(make([]byte, 0, len(group)*heatmapBinSize), binary.LittleEndian, group)
		if err != nil {
			return err
		}
		rows = append(rows, []any{id, int(key.level), key.tile.X, key.tile.Y, payload})
	}
	written, err := tx.CopyFrom(ctx, pgx.Identifier{"performance_heatmap_tiles"}, []string{"activity_id", "level", "tile_x", "tile_y", "bins"}, pgx.CopyFromRows(rows))
	if err != nil {
		return err
	}
	if written != int64(len(rows)) {
		return fmt.Errorf("heatmap cache wrote %d of %d tiles for activity %s", written, len(rows), id)
	}
	return nil
}

var heatmapBinSize = binary.Size(heatmap.Bin{})

func (r *PerformanceHeatmapRepo) VisitHeatmapBins(ctx context.Context, member domain.UserID, activities []port.HeatmapActivity, viewport port.HeatmapViewport, visit func(heatmap.Bin)) error {
	ids := make([]uuid.UUID, 0, len(activities))
	versions := make([]string, 0, len(activities))
	for _, activity := range activities {
		if activity.WithTrack {
			ids = append(ids, activity.ID.UUID())
			versions = append(versions, activity.Version)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var zones []domain.PrivacyZone
	if port.IsCommunityActivityRead(ctx) {
		var err error
		zones, err = NewVisibilityRepo(r.pool).ListPrivacyZones(ctx, member)
		if err != nil {
			return err
		}
	}
	args := []any{ids, versions, member.UUID(), int(viewport.Level), string(port.SportOrCycling(ctx))}
	filter, args := heatmapViewportSQL(viewport.Bounds, args)
	rows, err := dbtx(ctx, r.pool).Query(ctx, `SELECT t.bins
		FROM unnest($1::uuid[], $2::text[]) f(id,signature)
		JOIN activities a ON a.id=f.id AND a.user_id=$3 AND a.deleted_at IS NULL AND a.type=$5
		JOIN performance_heatmap_cache h ON h.activity_id=f.id AND h.signature=f.signature
		JOIN performance_heatmap_tiles t ON t.activity_id=f.id AND t.level=$4
		WHERE TRUE`+communityReadSQL(ctx, "a.")+filter+` ORDER BY t.activity_id, t.tile_x, t.tile_y`, args...)
	if err != nil {
		return fmt.Errorf("read heatmap tiles: %w", err)
	}
	defer rows.Close()
	return visitHeatmapTiles(rows, viewport.Level, zones, visit)
}

func visitHeatmapTiles(rows pgx.Rows, level heatmap.Level, zones []domain.PrivacyZone, visit func(heatmap.Bin)) error {
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return err
		}
		if len(raw)%heatmapBinSize != 0 {
			return fmt.Errorf("invalid heatmap tile length")
		}
		bins := make([]heatmap.Bin, len(raw)/heatmapBinSize)
		if _, err := binary.Decode(raw, binary.LittleEndian, bins); err != nil {
			return err
		}
		for _, bin := range bins {
			if !bin.Key.IntersectsPrivacyZone(level, zones) {
				visit(bin)
			}
		}
	}
	return rows.Err()
}

func heatmapViewportSQL(bounds *domain.CatalogSegmentBounds, args []any) (string, []any) {
	filter := ""
	if b := bounds; b != nil {
		low, high := heatmap.TileAt(heatmap.Project(b.MinLon, b.MinLat)), heatmap.TileAt(heatmap.Project(b.MaxLon, b.MaxLat))
		// A cell may straddle a tile boundary. Read the adjacent tiles too,
		// so lines and their full cumulative sums don't flicker at seams.
		args = append(args, max(0, low.Y-1), min(heatmap.TileCount-1, high.Y+1))
		filter = " AND t.tile_y BETWEEN $6 AND $7"
		width := high.X - low.X + 1
		if b.MinLon > b.MaxLon {
			width += heatmap.TileCount
		}
		if width < heatmap.TileCount-2 {
			west, east := (low.X+heatmap.TileCount-1)%heatmap.TileCount, (high.X+1)%heatmap.TileCount
			args = append(args, west, east)
			filter += ` AND (($8::smallint <= $9::smallint AND t.tile_x BETWEEN $8 AND $9)
				OR ($8 > $9 AND (t.tile_x >= $8 OR t.tile_x <= $9)))`
		}
	}
	return filter, args
}
