//go:build integration

package postgres

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/port"
)

func TestSegmentRepoAuthoringReads(t *testing.T) {
	ctx, pool := requirePool(t)
	users := NewUserRepo(pool)
	mk := func(name string) domain.UserID {
		uid := domain.UserID(uuid.New())
		suffix := uid.String()[:8]
		if err := users.CreateUser(ctx, domain.User{
			ID: uid, Username: name + "-" + suffix, Email: name + "-" + suffix + "@example.com",
			DisplayName: name, Role: domain.UserRoleUser, Status: domain.UserStatusActive, Units: domain.UserUnitsMetric,
		}, domain.Credentials{UserID: uid}); err != nil {
			t.Fatal(err)
		}
		return uid
	}
	owner, other := mk("owner"), mk("other")
	repo := NewSegmentRepo(pool)
	now := time.Now().UTC()
	line := encodePolyline5([]domain.GeoPoint{{Lat: 48.0, Lon: 11.0}, {Lat: 48.01, Lon: 11.0}}) // ~1.1 km north of 48N 11E
	seg, err := domain.NewNativeSegment(domain.SegmentID(uuid.New()), owner, domain.NativeSegmentInput{Name: "Int Hill " + owner.String()[:8], ActivityType: domain.ActivityTypeRide, Polyline: line, Scope: domain.SegmentScopeInstance}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveSegment(ctx, seg); err != nil {
		t.Fatalf("save: %v", err)
	}
	priv, _ := domain.NewNativeSegment(domain.SegmentID(uuid.New()), owner, domain.NativeSegmentInput{Name: "Priv " + owner.String()[:8], ActivityType: domain.ActivityTypeRide, Polyline: line}, now)
	if err := repo.SaveSegment(ctx, priv); err != nil {
		t.Fatal(err)
	}

	list, total, err := repo.ListSegments(ctx, other, domain.SegmentListFilter{Query: owner.String()[:8], Sort: domain.SegmentSortCreatedAtDesc})
	if err != nil || total != 2 || len(list) != 2 {
		t.Fatalf("other sees the instance and personal segments: %v total=%d %+v", err, total, list)
	}
	list, total, err = repo.ListSegments(ctx, owner, domain.SegmentListFilter{Query: owner.String()[:8], Scopes: []domain.SegmentScope{domain.SegmentScopePrivate}})
	if err != nil || total != 1 || list[0].ID != priv.ID {
		t.Fatalf("owner filters private: %v %d", err, total)
	}
	found, err := repo.SearchSegmentsInBBox(ctx, other, port.BoundingBox{MinLat: 47, MaxLat: 49, MinLon: 10, MaxLon: 12}, []domain.ActivityType{domain.ActivityTypeRide}, true, 50)
	if err != nil {
		t.Fatal(err)
	}
	hits := map[domain.SegmentID]bool{}
	for _, s := range found {
		hits[s.ID] = true
	}
	if !hits[seg.ID] || !hits[priv.ID] {
		t.Fatal("community segments missing from bbox search")
	}
	if n, err := repo.CountEffortsForSegment(ctx, seg.ID); err != nil || n != 0 {
		t.Fatalf("count: %d %v", n, err)
	}
	if cands, err := repo.ListSegmentEffortsFiltered(ctx, seg.ID, owner, domain.SegmentEffortQuery{FastestFirst: true}); err != nil || len(cands) != 0 {
		t.Fatalf("no efforts: %v %+v", err, cands)
	}
	if ok, err := repo.ViewerOwnsAccount(ctx, owner, domain.ExternalAccountID(uuid.New())); err != nil || ok {
		t.Fatalf("owns unknown account: %v %v", ok, err)
	}
	if err := repo.DeleteSegment(ctx, seg.ID); err != nil {
		t.Fatal(err)
	}
	_ = repo.DeleteSegment(ctx, priv.ID)
}

func encodePolyline5(points []domain.GeoPoint) string {
	var out []byte
	var prevLat, prevLon int64
	enc := func(v int64) {
		v <<= 1
		if v < 0 {
			v = ^v
		}
		for v >= 0x20 {
			out = append(out, byte((0x20|(v&0x1f))+63))
			v >>= 5
		}
		out = append(out, byte(v+63))
	}
	for _, p := range points {
		lat, lon := int64(p.Lat*1e5+0.5), int64(p.Lon*1e5+0.5)
		enc(lat - prevLat)
		enc(lon - prevLon)
		prevLat, prevLon = lat, lon
	}
	return string(out)
}

func TestSegmentEffortCandidatesPrefilter(t *testing.T) {
	ctx, pool := requirePool(t)
	owner, other := seedUser(t), seedUser(t)
	acts, segs, mod := NewActivityRepo(pool), NewSegmentRepo(pool), NewModerationRepo(pool)
	now := time.Now().UTC()
	seg, err := domain.NewNativeSegment(domain.SegmentID(uuid.New()), owner, domain.NativeSegmentInput{
		Name: "Prefilter " + owner.String()[:8], ActivityType: domain.ActivityTypeRide,
		Polyline: encodePolyline5([]domain.GeoPoint{{Lat: 48.0, Lon: 11.0}, {Lat: 48.01, Lon: 11.0}}), Scope: domain.SegmentScopeInstance,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := segs.SaveSegment(ctx, seg); err != nil {
		t.Fatal(err)
	}
	effort := func(uid domain.UserID, privacy domain.ActivityPrivacy, elapsed float64) domain.ActivityID {
		aid, sid := seedMaintenanceActivity(t, acts, uid, "")
		if privacy != domain.PrivacyPrivate {
			if _, err := pool.Exec(ctx, `UPDATE activities SET privacy=$2 WHERE id=$1`, aid.UUID(), string(privacy)); err != nil {
				t.Fatal(err)
			}
		}
		if err := segs.SaveSegmentEffort(ctx, domain.SegmentEffort{
			ID: domain.SegmentEffortID(uuid.New()), SegmentID: seg.ID, ActivityID: aid, ActivitySourceID: sid, UserID: uid,
			StartTime: now, ElapsedS: elapsed, MovingS: elapsed, EndOffset: 1,
		}); err != nil {
			t.Fatal(err)
		}
		return aid
	}
	ownPrivate := effort(owner, domain.PrivacyPrivate, 100)
	otherPublic := effort(other, domain.PrivacyPublic, 110)
	otherPrivate := effort(other, domain.PrivacyPrivate, 90)
	hidden := effort(other, domain.PrivacyPublic, 80)
	deleted := effort(other, domain.PrivacyPublic, 70)
	if err := mod.SetActivityHidden(ctx, hidden, true); err != nil {
		t.Fatal(err)
	}
	if err := acts.SoftDeleteActivity(ctx, deleted, now); err != nil {
		t.Fatal(err)
	}

	cands, err := segs.ListSegmentEffortsFiltered(ctx, seg.ID, owner, domain.SegmentEffortQuery{FastestFirst: true, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 3 || cands[0].Effort.ActivityID != otherPrivate || cands[1].Effort.ActivityID != ownPrivate || cands[2].Effort.ActivityID != otherPublic {
		t.Fatalf("prefilter: %+v", cands)
	}
	ranks, err := segs.ListEffortsForSegment(ctx, seg.ID, owner, port.LeaderboardScopeInstance, 1, 0)
	if err != nil || len(ranks) != 1 || ranks[0].ActivityID != otherPrivate || ranks[0].InstanceRank != 1 ||
		!ranks[0].IsInstanceRecord || domain.Deref(ranks[0].AvgSpeedMps) != seg.DistanceM/90 {
		t.Fatalf("live leaderboard after moderation: %+v, %v", ranks, err)
	}
	stats, err := segs.UserSegmentStats(ctx, other)
	if err != nil || stats.Efforts != 3 || stats.PRs != 1 || stats.CRs != 1 {
		t.Fatalf("segment summary after moderation: %+v, %v", stats, err)
	}
	summary, err := segs.ListUserSegmentsByEffortCount(ctx, other, "ride", 50, 0)
	if err != nil || len(summary) != 1 || !summary[0].HasPR || !summary[0].HasCR {
		t.Fatalf("segment list after moderation: %+v, %v", summary, err)
	}
	_ = segs.DeleteSegment(ctx, seg.ID)
}
