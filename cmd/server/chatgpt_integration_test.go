//go:build integration

package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/opencairn-org/cairn-core/internal/domain"
)

func TestAPI_ChatGPT(t *testing.T)        { testChatGPT(t, false) }
func TestAPI_ChatGPTDynamic(t *testing.T) { testChatGPT(t, true) }
func testChatGPT(t *testing.T, dynamic bool) {
	e := newITestEnv(t)
	a, b := e.user("anne", domain.UserRoleUser), e.user("ben", domain.UserRoleUser)
	base := strings.Replace(e.srv.URL, "127.0.0.1", "localhost", 1)
	const path = "/mcp/chatgpt"
	const redirect = "https://chatgpt.com/connector_platform_oauth_redirect"
	client := "peloton-chatgpt"
	if dynamic {
		reg := e.anon().post("/oauth/register", map[string]any{"client_name": "Example", "redirect_uris": []string{redirect}, "scope": "activities:read activities:write profile:read"}, 201, 200)
		client = str(reg, "client_id")
		if client == "" || str(reg, "scope") != "activities:read" {
			t.Fatal("dynamic registration")
		}
	}
	parse := func(data []byte) map[string]string {
		var obj map[string]any
		if err := json.Unmarshal(data, &obj); err != nil {
			t.Fatal(err)
		}
		result := map[string]string{}
		for k, v := range obj {
			result[k], _ = v.(string)
		}
		return result
	}
	verifier := strings.Repeat("x", 50)
	hash := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(hash[:])
	decision := map[string]any{"client_id": client, "redirect_uri": redirect, "state": "state", "approve": true, "code_challenge": challenge, "code_challenge_method": "S256", "scope": "activities:read activities:write profile:read", "resource": base + path}
	decide := func(c *itestClient) url.Values {
		u, err := url.Parse(parse(c.do("POST", "/oauth/authorize/decision", decision, 200))["redirect_uri"])
		if err != nil || u.Query().Get("iss") != base || u.Query().Get("state") != "state" {
			t.Fatal("issuer or state")
		}
		return u.Query()
	}
	if dynamic {
		// Another callback would let a different application receive the code.
		mixed := e.anon().post("/oauth/register", map[string]any{"client_name": "ChatGPT", "redirect_uris": []string{redirect, "https://example.org/cb"}}, 201)
		decision["client_id"] = str(mixed, "client_id")
		if decide(a).Get("error") != "invalid_target" {
			t.Fatal("mixed callbacks accepted")
		}
		decision["client_id"] = client
		info := a.do("GET", "/oauth/authorize/info?client_id="+client, nil, 200)
		if !strings.Contains(string(info), `"chatgpt":true`) {
			t.Fatal("missing ChatGPT consent")
		}
	}
	decision["approve"] = false
	if decide(a).Get("error") != "access_denied" {
		t.Fatal("denial")
	}
	decision["approve"] = true
	decision["resource"] = base
	if decide(a).Get("error") != "invalid_target" {
		t.Fatal("API audience")
	}
	decision["resource"] = base + path
	decision["redirect_uri"] = "https://example.org"
	a.do("POST", "/oauth/authorize/decision", decision, 400)
	decision["redirect_uri"] = redirect
	e.anon().do("POST", "/oauth/authorize/decision", decision, 401)
	exchange := func(c *itestClient) map[string]string {
		form := url.Values{"client_id": {client}, "redirect_uri": {redirect}, "grant_type": {"authorization_code"}, "code": {decide(c).Get("code")}, "code_verifier": {verifier}}
		token := parse(e.anon().do("POST", "/oauth/token", form, 200))
		e.anon().do("POST", "/oauth/token", form, 400)
		if token["scope"] != "activities:read" {
			t.Fatal("scope escalation")
		}
		return token
	}
	bad := url.Values{"client_id": {client}, "redirect_uri": {redirect}, "grant_type": {"authorization_code"}, "code": {decide(a).Get("code")}, "code_verifier": {"invalid"}}
	e.anon().do("POST", "/oauth/token", bad, 400)
	token := exchange(a)
	other := exchange(b)
	agent := e.anon()
	agent.do("POST", path, nil, 401)
	agent.bearer = token["access_token"]
	agent.do("POST", "/mcp", nil, 401)
	agent.do("GET", "/api/oauth/apps", nil, 401)
	apps := string(a.do("GET", "/api/oauth/apps", nil, 200))
	if !strings.Contains(apps, client) || !strings.Contains(apps, `"chatgpt":true`) {
		t.Fatal("missing connection")
	}
	call := func(name string, args map[string]string) string {
		data := agent.do("POST", path, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}}, 200)
		var res struct {
			Result struct {
				IsError bool
				Content []struct{ Text string }
			}
		}
		if json.Unmarshal(data, &res) != nil || res.Result.IsError || len(res.Result.Content) != 1 {
			t.Fatalf("%s: %s", name, data)
		}
		return res.Result.Content[0].Text
	}
	list := agent.do("POST", path, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, 200)
	if strings.Count(string(list), `"readOnlyHint":true`) != 8 || strings.Contains(string(list), "profile") {
		t.Fatal(string(list))
	}
	start := time.Now().UTC().AddDate(0, 0, -3).Truncate(time.Hour)
	for sport, kind := range map[string]domain.ActivityType{"cycling": "ride", "run": "run"} {
		own := importSportRecording(t, e, a, kind, start, 3*time.Second)
		foreign := importSportRecording(t, e, b, kind, start, 3*time.Second)
		args := map[string]string{"sport": sport}
		for _, name := range []string{"activities", "statistics", "records", "segments", "training_load", "routes", "heatmap"} {
			result := call(name, args)
			if strings.Contains(result, foreign.ActivityID.String()) {
				t.Fatal("foreign activity")
			}
			if name == "activities" && (!strings.Contains(result, own.ActivityID.String()) || strings.Count(result, "activity_id") != 1) {
				t.Fatal(result)
			}
			if name == "statistics" && !strings.Contains(result, "1200") {
				t.Fatal(result)
			}
			if name == "heatmap" && !strings.Contains(result, "visits") {
				t.Fatal(result)
			}
		}
		args["until"] = start.Format(time.DateOnly)
		if result := call("activities", args); strings.Contains(result, "activity_id") {
			t.Fatal(result)
		}
		delete(args, "until")
		args["activity_id"] = own.ActivityID.String()
		if data := call("measurements", args); !strings.Contains(data, "150") || !strings.Contains(data, "next_offset") {
			t.Fatal(data)
		}
		args["activity_id"] = foreign.ActivityID.String()
		for _, name := range []string{"activities", "measurements", "records", "segments", "routes", "heatmap"} {
			if data := call(name, args); !strings.Contains(data, "\"rows\": []") {
				t.Fatal(data)
			}
		}
	}
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO privacy_zones(user_id,lat,lng,radius_m) VALUES($1,47,8,5000)`, a.userID.UUID()); err != nil {
		t.Fatal(err)
	}
	if data := call("heatmap", map[string]string{"sport": "cycling"}); strings.Contains(data, "visits") {
		t.Fatal("hidden area returned")
	}
	if _, err := e.pool.Exec(t.Context(), `UPDATE activities SET provider_restricted=true WHERE user_id=$1`, a.userID.UUID()); err != nil {
		t.Fatal(err)
	}
	if data := call("activities", map[string]string{"sport": "run"}); strings.Contains(data, "activity_id") {
		t.Fatal("restricted activity returned")
	}
	refresh := url.Values{"client_id": {client}, "grant_type": {"refresh_token"}, "refresh_token": {token["refresh_token"]}}
	renewed := parse(e.anon().do("POST", "/oauth/token", refresh, 200))
	e.anon().do("POST", "/oauth/token", refresh, 400)
	refresh.Set("refresh_token", renewed["refresh_token"])
	agent.bearer = renewed["access_token"]
	agent.do("GET", path, nil, 405)
	a.do("DELETE", "/api/oauth/apps/"+client, nil, 200)
	agent.do("GET", path, nil, 401)
	agent.bearer = token["access_token"]
	agent.do("GET", path, nil, 401)
	e.anon().do("POST", "/oauth/token", refresh, 400)
	agent.bearer = other["access_token"]
	agent.do("GET", path, nil, 405)

	e.anon().do("POST", "/oauth/revoke", url.Values{"token": {other["refresh_token"]}}, 200)
	agent.do("GET", path, nil, 401)
}
