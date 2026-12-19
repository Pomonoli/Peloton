package mcp

import (
	"encoding/json"
	"testing"
)

func TestReportParameters(t *testing.T) {
	for _, raw := range []string{
		`{}`,
		`{"sport":"swim"}`,
		`{"sport":"run","user_id":"other"}`,
		`{"sport":"run","from":"2026-02-29"}`,
		`{"sport":"run","from":"2026-03-01","until":"2026-02-01"}`,
		`{"sport":"cycling","offset":-1}`,
		`{"sport":"cycling","limit":101}`,
		`{"sport":"run","activity_id":"other"}`,
	} {
		if _, ok := parseFilter(toolCallParams{Name: "activities", Arguments: json.RawMessage(raw)}); ok {
			t.Errorf("accepted %s", raw)
		}
	}
	p := toolCallParams{Name: "activities", Arguments: json.RawMessage(`{"sport":"cycling","limit":50,"offset":100,"from":"2025-01-01","until":"2025-02-01"}`)}
	if f, ok := parseFilter(p); !ok || f.Sport != "ride" || f.Limit != 50 || f.Offset != 100 || f.Until.Sub(*f.From).Hours() != 31*24 {
		t.Fatalf("invalid filter %+v", f)
	}
	p.Name = "measurements"
	if _, ok := parseFilter(p); ok {
		t.Fatal("stream without activity")
	}
}
