package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/port"
)

// Exclude mixed recordings too. Merged summaries may contain provider data
// even when the primary stream is a different recording.
const exportRestrictions = ` AND NOT a.hidden_by_admin AND NOT a.provider_restricted
 AND NOT EXISTS (SELECT 1 FROM activity_sources x WHERE x.activity_id=a.id AND x.provider='strava')`

func (r *ActivityRepo) OwnStress(ctx context.Context, uid domain.UserID, sport domain.ActivityType, end time.Time) ([]port.TrainingStressDay, error) {
	return r.stressDays(port.WithSport(ctx, sport), uid, end, exportRestrictions)
}

const ownActivities = `WITH own AS (
 SELECT a.* FROM activities a WHERE a.user_id=$1 AND a.type=$2 AND a.deleted_at IS NULL
 AND ($3::timestamptz IS NULL OR a.start_time >= $3)
 AND ($4::timestamptz IS NULL OR a.start_time < $4)
 AND ($5::uuid IS NULL OR a.id=$5)` + exportRestrictions + `
) `
const ownStream = ` FROM own a JOIN activity_sources src ON src.id=a.primary_stream_source_id
 AND src.user_id=a.user_id AND src.activity_id=a.id AND src.status='active'
 JOIN activity_streams st ON st.activity_source_id=src.id `

var reportSQL = map[string]string{
	"activities": `SELECT id::text activity_id,type,discipline,start_time,moving_duration_s,elapsed_duration_s,
 distance_m,elevation_gain_m,elevation_loss_m,avg_heart_rate_bpm,max_heart_rate_bpm,avg_speed_mps,max_speed_mps,
 avg_power_w,normalized_power_w,avg_cadence,calories_kcal,tss,intensity_factor,is_race,is_virtual
 FROM own ORDER BY start_time DESC,id`,
	"statistics": `SELECT count(*) activities,sum(distance_m) distance_m,sum(moving_duration_s) moving_s,
 sum(elevation_gain_m) ascent_m,sum(elevation_loss_m) descent_m,sum(tss) tss,count(tss) scored,
 min(start_time) first_activity,max(start_time) last_activity FROM own`,
	"measurements": `SELECT st.ts,st.distance_m,st.speed_mps,st.altitude_m,st.heart_rate_bpm,st.power_w,st.cadence,
 st.grade,st.stride_length_m,st.ground_contact_time_ms` + ownStream + ` ORDER BY st.ts`,
	"records": `SELECT DISTINCT ON (b.metric,b.window_kind,b.window_value)
 b.metric,b.window_kind,b.window_value,b.achieved_value,b.ts,a.id::text activity_id
 FROM own a JOIN best_efforts b ON b.activity_id=a.id AND b.user_id=a.user_id AND b.activity_type=a.type
 JOIN activity_sources src ON src.id=b.activity_source_id AND src.activity_id=a.id AND src.user_id=a.user_id AND src.status='active'
 WHERE ` + elevationEffortSourceSQL("b.") + `
 ORDER BY b.metric,b.window_kind,b.window_value,CASE WHEN b.metric='pace' THEN b.achieved_value ELSE -b.achieved_value END,b.ts,b.id`,
	"segments": `SELECT e.segment_id::text,a.id::text activity_id,e.start_time,e.elapsed_s,e.moving_s,e.avg_heart_rate_bpm,e.avg_speed_mps,e.avg_power_w
 FROM own a JOIN segment_efforts e ON e.activity_id=a.id AND e.user_id=a.user_id
 JOIN activity_sources src ON src.id=e.activity_source_id AND src.activity_id=a.id AND src.user_id=a.user_id AND src.status='active'
 JOIN segments s ON s.id=e.segment_id AND s.source='cairn' AND s.activity_type=a.type
 AND (s.owner_user_id=a.user_id OR s.scope='instance')
 ORDER BY e.start_time DESC,e.id`,
	"routes": `SELECT m.route_id::text,t.kind,count(*) visits,avg(a.distance_m) avg_distance_m,min(a.moving_duration_s) fastest_s,max(a.start_time) last_visit
 FROM own a JOIN recorded_route_matches m ON m.activity_id=a.id
 JOIN recorded_route_tracks t ON t.activity_id=a.id AND t.source_id=a.primary_stream_source_id
 JOIN recorded_routes rr ON rr.id=m.route_id AND rr.activity_type=a.type
 GROUP BY m.route_id,t.kind ORDER BY visits DESC,m.route_id,t.kind`,
	"heatmap": `SELECT round(st.latitude::numeric,1)::float8 latitude,round(st.longitude::numeric,1)::float8 longitude,
 count(DISTINCT a.id) visits` + ownStream + `
 WHERE st.latitude BETWEEN -90 AND 90 AND st.longitude BETWEEN -180 AND 180
 AND NOT EXISTS (SELECT 1 FROM privacy_zones z WHERE z.user_id=a.user_id AND ST_DWithin(
 ST_SetSRID(ST_MakePoint(z.lng,z.lat),4326)::geography,ST_SetSRID(ST_MakePoint(st.longitude,st.latitude),4326)::geography,z.radius_m,false))
 GROUP BY 1,2 ORDER BY visits DESC,1,2`,
}

func (r *ActivityRepo) OwnReport(ctx context.Context, uid domain.UserID, report string, f port.SportsFilter) ([]map[string]any, error) {
	query, ok := reportSQL[report]
	if !ok || (report == "measurements" && f.Activity == nil) {
		return nil, errors.New("invalid report")
	}
	var id any
	if f.Activity != nil {
		id = f.Activity.UUID()
	}
	rows, err := r.pool.Query(ctx, ownActivities+query+" LIMIT $6 OFFSET $7", uid.UUID(), string(f.Sport), f.From, f.Until, id, f.Limit+1, f.Offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToMap)
}
