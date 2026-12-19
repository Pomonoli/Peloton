package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/port"
	"github.com/opencairn-org/cairn-core/internal/usecase/trainingload"
)

const ChatPath = "/mcp/chatgpt"

var reports = []struct{ name, description string }{
	{"activities", "List my eligible activities newest first, or get details by activity_id. Includes heart rate, speed, distance, elevation and stress."},
	{"statistics", "Total my distance, elevation, moving time and training stress for the selected period. Omit dates for lifetime totals."},
	{"measurements", "Read my chronological sensor samples for one activity. Use the activity_id returned by activities."},
	{"records", "Find my best efforts per metric and window in this period. Pace is seconds/km, speed m/s, power W."},
	{"segments", "List my timed native segment efforts, newest first. Compare equal segment IDs."},
	{"routes", "Group my recordings by matched route and show frequency and fastest moving time."},
	{"heatmap", "Count my activities per approximate 0.1 degree cell outside privacy zones. Use narrow periods for large histories."},
	{"training_load", "Read daily TSS, CTL, ATL and TSB (Form), warmed up using prior eligible activities. Defaults to the last 28 days. Maximum 366 days."},
}

func chatTools() []map[string]any {
	var tools []map[string]any
	for _, rep := range reports {
		props := map[string]any{
			"sport":  map[string]any{"type": "string", "enum": []string{"cycling", "run"}},
			"from":   map[string]string{"type": "string", "format": "date", "description": "Inclusive UTC date."},
			"until":  map[string]string{"type": "string", "format": "date", "description": "Exclusive UTC date."},
			"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": 100, "default": 25},
			"offset": map[string]any{"type": "integer", "minimum": 0, "description": "Use next_offset from the previous page."},
		}
		if rep.name != "training_load" {
			props["activity_id"] = map[string]string{"type": "string", "format": "uuid"}
		}
		required := []string{"sport"}
		if rep.name == "measurements" {
			required = append(required, "activity_id")
		}
		schema := objSchema(props, required)
		schema["additionalProperties"] = false
		security := []any{map[string]any{"type": "oauth2", "scopes": []string{domain.ScopeActivitiesRead}}}
		tools = append(tools, map[string]any{"name": rep.name, "description": rep.description, "inputSchema": schema,
			"annotations":     map[string]bool{"readOnlyHint": true, "destructiveHint": false, "openWorldHint": false, "idempotentHint": true},
			"securitySchemes": security, "_meta": map[string]any{"securitySchemes": security}})
	}
	return tools
}

func parseFilter(p toolCallParams) (port.SportsFilter, bool) {
	var a struct {
		Sport, From, Until string
		ID                 string `json:"activity_id"`
		Limit              *int
		Offset             int
	}
	var f port.SportsFilter
	dec := json.NewDecoder(bytes.NewReader(p.Arguments))
	dec.DisallowUnknownFields()
	if dec.Decode(&a) != nil {
		return f, false
	}
	switch a.Sport {
	case "cycling":
		f.Sport = "ride"
	case "run":
		f.Sport = "run"
	default:
		return f, false
	}
	f.Limit = 25
	if a.Limit != nil {
		f.Limit = *a.Limit
	}
	f.Offset = a.Offset
	if f.Offset < 0 || f.Limit < 1 || f.Limit > 100 {
		return f, false
	}
	if a.ID != "" {
		id, err := domain.ParseUUID[domain.ActivityID](a.ID)
		if err != nil || p.Name == "training_load" {
			return f, false
		}
		f.Activity = &id
	} else if p.Name == "measurements" {
		return f, false
	}
	for target, value := range map[**time.Time]string{&f.From: a.From, &f.Until: a.Until} {
		if value != "" {
			d, err := time.Parse(time.DateOnly, value)
			if err != nil {
				return f, false
			}
			*target = &d
		}
	}
	if p.Name == "training_load" {
		if f.Until == nil {
			d := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1)
			f.Until = &d
		}
		if f.From == nil {
			d := f.Until.AddDate(0, 0, -28)
			f.From = &d
		}
		if f.Until.Sub(*f.From) > 366*24*time.Hour || f.Until.After(time.Now().UTC().AddDate(0, 0, 2)) {
			return f, false
		}
	}
	return f, f.From == nil || f.Until == nil || f.From.Before(*f.Until)
}

func (s *Server) chatReport(ctx context.Context, uid domain.UserID, p toolCallParams) (any, *jsonrpcError) {
	known := false
	for _, rep := range reports {
		if rep.name == p.Name {
			known = true
			break
		}
	}
	if !known {
		return nil, &jsonrpcError{Code: -32602, Message: "unknown tool"}
	}
	f, ok := parseFilter(p)
	if !ok {
		return toolError("Use cycling or run, valid UTC dates and paging, and an activity UUID for measurements."), nil
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var rows []map[string]any
	var err error
	if p.Name == "training_load" {
		stress, e := s.Sports.OwnStress(ctx, uid, f.Sport, *f.Until)
		err = e
		for i, d := range trainingload.RecordedSeries(stress, *f.From, *f.Until) {
			if i >= f.Offset {
				rows = append(rows, map[string]any{"date": d.Date, "tss": d.TSS, "has_tss": d.HasTSS, "ctl": d.CTL, "atl": d.ATL, "form": d.TSB})
			}
			if len(rows) > f.Limit {
				break
			}
		}
	} else {
		rows, err = s.Sports.OwnReport(ctx, uid, p.Name, f)
	}
	if err != nil {
		return toolError("Report unavailable. Try a shorter period."), nil
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	out := map[string]any{"sport": f.Sport, "coverage": "Only eligible personal recordings. Excludes restricted, moderated and Strava-linked activities."}
	if len(rows) > f.Limit {
		out["next_offset"] = f.Offset + f.Limit
		rows = rows[:f.Limit]
	}
	out["rows"] = rows
	return toolJSON(out)
}
