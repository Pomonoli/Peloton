//go:build integration

package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/usecase/dashboard"
)

func TestAPI_CyclingRiderEligibility(t *testing.T) {
	ctx := t.Context()
	env := newITDiscoveryEnv(t)
	startITConsumers(t, env, startFollowUpConsumer)
	system := env.user("admin", domain.UserRoleAdmin)
	rider := env.user("rider-admin", domain.UserRoleAdmin)
	peer := env.user("rider-member", domain.UserRoleUser)

	start := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, -4)
	upload := func(c *itestClient, day, watts int) map[string]any {
		t.Helper()
		return c.upload("ride.gpx", performanceGPX(start.AddDate(0, 0, day), time.Second, 145, watts))
	}
	systemRide := upload(system, 0, 430)
	upload(system, 1, 410)
	riderRide := upload(rider, 2, 300)
	peerRide := upload(peer, 3, 260)
	waitForPersonalPower(t, system, 430)
	waitForPersonalPower(t, rider, 300)
	waitForPersonalPower(t, peer, 260)

	t.Run("directory, profile and management", func(t *testing.T) {
		type member struct {
			ID, Username  string
			ActivityCount int `json:"activity_count"`
		}
		for _, path := range []string{"/api/riders", "/api/friends"} {
			var directory struct{ Members []member }
			routeJSON(t, system, path, &directory)
			if len(directory.Members) != 2 || !slices.ContainsFunc(directory.Members, func(m member) bool {
				return m.ID == rider.userID.String() && m.Username == rider.name && m.ActivityCount == 1
			}) || slices.ContainsFunc(directory.Members, func(m member) bool { return m.ID == system.userID.String() }) {
				t.Fatalf("invalid community directory: %+v", directory.Members)
			}
		}
		var adminPage struct{ Users []member }
		routeJSON(t, system, "/api/admin/users", &adminPage)
		if len(adminPage.Users) != 3 || !slices.ContainsFunc(adminPage.Users, func(m member) bool {
			return m.ID == system.userID.String() && m.ActivityCount == 2
		}) {
			t.Fatalf("system account or stored rides absent from admin page: %+v", adminPage.Users)
		}
		rider.do(http.MethodGet, "/api/admin/users/"+system.userID.String(), nil, http.StatusOK)
		peer.do(http.MethodGet, "/api/admin/users", nil, http.StatusForbidden)

		for _, key := range []string{"AdMiN", system.userID.String()} {
			peer.do(http.MethodGet, "/api/members/"+key, nil, http.StatusNotFound)
			for _, path := range []string{
				"/api/activities/feed", "/api/stats/speed-distance", "/api/activities/heatmap",
				"/api/activities/heatmap/performance", "/api/records", "/api/segments/catalog",
			} {
				peer.do(http.MethodGet, path+"?member="+key, nil, http.StatusNotFound)
			}
		}
		system.do(http.MethodGet, "/api/profiles/admin", nil, http.StatusNotFound)
		peer.do(http.MethodGet, "/api/profiles/"+rider.name, nil, http.StatusOK)
		peer.do(http.MethodGet, "/api/members/"+rider.userID.String(), nil, http.StatusOK)

		activityPath := "/api/activities/" + str(systemRide, "activity_id")
		peer.do(http.MethodGet, activityPath+"/projected", nil, http.StatusForbidden)
		peer.do(http.MethodGet, activityPath+"/export/options", nil, http.StatusNotFound)
		link := system.post(activityPath+"/share", nil, http.StatusOK)
		peer.do(http.MethodGet, "/api/shared/"+str(link, "token"), nil, http.StatusForbidden)
		const getActivity = "/cairn.v1.ActivityService/GetActivity"
		system.rpc(getActivity, map[string]any{"id": str(systemRide, "activity_id")}, http.StatusOK)
		peer.rpc(getActivity, map[string]any{"id": str(systemRide, "activity_id")}, http.StatusNotFound)
		peer.rpc(getActivity, map[string]any{"id": str(riderRide, "activity_id")}, http.StatusOK)
		var scatter []struct{ ID string }
		routeJSON(t, system, "/api/stats/speed-distance", &scatter)
		if len(scatter) != 0 {
			t.Fatalf("system account appeared in its own speed-distance view: %+v", scatter)
		}
		routeJSON(t, peer, "/api/stats/speed-distance?member="+rider.name, &scatter)
		if len(scatter) != 1 || scatter[0].ID != str(riderRide, "activity_id") {
			t.Fatalf("named admin rider's speed-distance data missing: %+v", scatter)
		}
	})

	t.Run("heatmap and territory", func(t *testing.T) {
		all := readPerformanceMap(t, system, "level=2&riders=all")
		if all.WithTrack != 2 || all.Matched != 2 || len(all.GeoJSON.Features) == 0 {
			t.Fatalf("all-rider heatmap included the system account or missed a rider: %+v", all)
		}
		properties := all.GeoJSON.Features[0].Properties
		var discovery struct {
			Riders []struct{ ID, Username string }
		}
		routeJSON(t, system, "/api/activities/heatmap/discover?riders=all&cell="+properties.Cell, &discovery)
		if len(discovery.Riders) != 2 || slices.ContainsFunc(discovery.Riders, func(m struct{ ID, Username string }) bool {
			return m.ID == system.userID.String()
		}) {
			t.Fatalf("invalid heatmap discovery riders: %+v", discovery.Riders)
		}
		if personal := readPerformanceMap(t, system, ""); personal.Matched != 0 {
			t.Fatalf("system account was the default heatmap rider: %+v", personal)
		}
		system.do(http.MethodGet, "/api/activities/"+str(systemRide, "activity_id")+"/heatmap-track", nil, http.StatusNotFound)
		peer.do(http.MethodGet, "/api/activities/"+str(riderRide, "activity_id")+"/heatmap-track", nil, http.StatusOK)

		var pending struct{ Pending int }
		if err := json.Unmarshal(system.do(http.MethodGet, territoryPath, nil, http.StatusAccepted), &pending); err != nil || pending.Pending != 2 {
			t.Fatalf("territory queued ineligible rides: %+v, %v", pending, err)
		}
		var territory dashboard.TerritoryMap
		routeJSON(t, system, territoryPath, &territory)
		if len(territory.Legend) != 2 || !slices.ContainsFunc(territory.Legend, func(m dashboard.TerritoryLegendEntry) bool {
			return m.ID == rider.userID.String()
		}) || slices.ContainsFunc(territory.Legend, func(m dashboard.TerritoryLegendEntry) bool {
			return m.ID == system.userID.String()
		}) {
			t.Fatalf("invalid territory riders: %+v", territory.Legend)
		}
		var tile struct{ Distances []dashboard.TerritoryDistance }
		routeJSON(t, system, territoryLocation, &tile)
		if len(tile.Distances) != 2 || tile.Distances[0].RiderID == system.userID.String() || tile.Distances[1].RiderID == system.userID.String() {
			t.Fatalf("system distance contributed to territory: %+v", tile.Distances)
		}
	})

	t.Run("segments, records and head-to-head", func(t *testing.T) {
		segment := domain.Segment{
			ID: domain.SegmentID(uuid.New()), Source: domain.SegmentSourceNative,
			OwnerUserID: &system.userID, Scope: domain.SegmentScopeInstance, Name: "Fast Lane",
			Polyline: "gt{}G_hzo@o}@_q@", PolylinePrecision: 5, DistanceM: 1000, ActivityType: domain.ActivityTypeRide,
		}
		if err := env.app.Segments.SaveSegment(ctx, segment); err != nil {
			t.Fatal(err)
		}
		for _, result := range []struct {
			user    *itestClient
			ride    map[string]any
			elapsed float64
			rank    int
		}{
			{system, systemRide, 75, 1},
			{rider, riderRide, 100, 2},
			{peer, peerRide, 110, 3},
		} {
			effort := domain.SegmentEffort{
				ID: domain.SegmentEffortID(uuid.New()), SegmentID: segment.ID, UserID: result.user.userID,
				ActivityID:       domain.ActivityID(uuid.MustParse(str(result.ride, "activity_id"))),
				ActivitySourceID: domain.SourceID(uuid.MustParse(str(result.ride, "source_id"))),
				StartTime:        start, ElapsedS: result.elapsed, MovingS: result.elapsed, EndOffset: 100,
				InstanceRank: result.rank, IsInstanceRecord: result.rank == 1,
			}
			if err := env.app.Segments.SaveSegmentEffort(ctx, effort); err != nil {
				t.Fatal(err)
			}
		}
		if board := segmentBoard(t, system, segment.ID.String()); len(board) != 2 || board[0].UserID != rider.userID.String() || board[0].Rank != 1 {
			t.Fatalf("invalid segment board: %+v", board)
		}
		if rows := catalog(t, system, "?q=Fast+Lane"); len(rows) != 1 || rows[0].MemberCount != 2 || rows[0].TotalAttempts != 2 || rows[0].Elapsed != 100 {
			t.Fatalf("invalid segment totals: %+v", rows)
		}
		activityID := domain.ActivityID(uuid.MustParse(str(riderRide, "activity_id")))
		efforts, err := env.app.Segments.ListEffortsForActivity(ctx, activityID)
		if err != nil || len(efforts) != 1 || efforts[0].InstanceRank != 1 || !efforts[0].IsInstanceRecord {
			t.Fatalf("stored system rank affected current effort: %+v, %v", efforts, err)
		}
		const records = "/api/records/leaderboards/ride/power/duration/300"
		board := readRecordBoard(t, system, records)
		if len(board) != 2 || board[0].MemberCount != 2 || board[0].Result == nil ||
			board[0].Result.Username != rider.name || board[0].Result.Rank != 1 || board[0].Result.AchievedValue != 300 {
			t.Fatalf("invalid community record board: %+v", board)
		}
		for _, endpoint := range []string{"/api/head-to-head", "/api/head-to-head/shared"} {
			peer.do(http.MethodGet, endpoint+"?second="+system.name, nil, http.StatusNotFound)
			peer.do(http.MethodGet, endpoint+"?first="+system.userID.String()+"&second="+rider.name, nil, http.StatusNotFound)
			system.do(http.MethodGet, endpoint+"?second="+peer.name, nil, http.StatusNotFound)
			system.do(http.MethodGet, endpoint+"?first="+rider.name+"&second="+peer.name, nil, http.StatusOK)
		}
	})
}

func TestAPI_CyclingRiderEligibilityForFavoriteRoutes(t *testing.T) {
	env := newITestEnv(t)
	ctx := t.Context()
	system := env.user("admin", domain.UserRoleAdmin)
	rider := env.user("route-admin", domain.UserRoleAdmin)
	peer := env.user("route-member", domain.UserRoleUser)
	start := time.Date(2025, 7, 1, 8, 0, 0, 0, time.UTC)
	add := func(c *itestClient, day int, latitude, speed float64) domain.ActivityID {
		t.Helper()
		stream := routeLoop(start.AddDate(0, 0, day), 0, false, speed, latitude)
		return ingestRecordedRide(t, c, stream, 4000, 70).ActivityID
	}
	anchor := add(system, 0, 51, 16)
	add(system, 1, 51, 16)
	add(system, 2, 51, 16)
	add(system, 3, 52, 16)
	add(system, 4, 52, 16)
	first := add(rider, 5, 51, 10)
	second := add(rider, 6, 51, 10)
	third := add(peer, 7, 51, 9)
	for {
		ok, err := env.app.RouteProcessor.ProcessOne(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
	}
	var routeID string
	if err := env.pool.QueryRow(ctx, "SELECT route_id::text FROM recorded_route_matches WHERE activity_id = $1", anchor.UUID()).Scan(&routeID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.pool.Exec(ctx, "UPDATE recorded_routes SET anchor_id = $1 WHERE id = $2::text::uuid", anchor.UUID(), routeID); err != nil {
		t.Fatal(err)
	}
	if err := env.app.Activities.SetStartLocation(ctx, anchor, new(51.0), new(4.0), "System Place"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []domain.ActivityID{first, second, third} {
		if err := env.app.Activities.SetStartLocation(ctx, id, new(51.0), new(4.0), "Rider Place"); err != nil {
			t.Fatal(err)
		}
	}

	for _, path := range []string{"/api/routes?unridden=true", "/api/routes?rider=" + rider.name, "/api/routes/map"} {
		var listed catalogResult
		routeJSON(t, system, path, &listed)
		if len(listed.Routes) != 1 || (path != "/api/routes/map" && listed.Total != 1) {
			t.Fatalf("system-only route was listed or shared route was lost: %+v", listed)
		}
		got := listed.Routes[0]
		if got.ID != routeID || got.Name != "Rider Place Loop" || got.Rides != 3 || got.RiderCount != 2 ||
			len(got.Riders) != 2 || got.Riders[0].Username != rider.name || got.Riders[0].Rides != 2 || got.BestSpeed > 37 {
			t.Fatalf("invalid route representative or aggregate: %+v", got)
		}
	}
	var excluded catalogResult
	routeJSON(t, peer, "/api/routes?rider=ADMIN", &excluded)
	if excluded.Total != 0 {
		t.Fatalf("filter returned system-owned rides: %+v", excluded)
	}
	var detail struct {
		Recent []struct{ ID string }
	}
	routeJSON(t, peer, "/api/routes/"+routeID, &detail)
	if len(detail.Recent) != 3 || detail.Recent[0].ID != third.String() || detail.Recent[2].ID != first.String() {
		t.Fatalf("invalid recent rides: %+v", detail.Recent)
	}
	var storedAnchor string
	if err := env.pool.QueryRow(ctx, "SELECT anchor_id::text FROM recorded_routes WHERE id = $1::text::uuid", routeID).Scan(&storedAnchor); err != nil || storedAnchor != anchor.String() {
		t.Fatalf("stored system route anchor changed: %s, %v", storedAnchor, err)
	}
}
