package dashboard

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/LuuKhoaHoc/router-mux/internal/quota"
)

var now = time.Date(2026, 12, 21, 1, 0, 0, 0, time.UTC)

func TestOldRowsStayReadableAndUnknown(t *testing.T) {
	old := map[string]any{"ts": float64(now.Unix() - 100), "provider": "aleam", "model": "cx/gpt-6-luna",
		"status": float64(200), "effort": "medium"}
	fresh := map[string]any{"ts": float64(now.Unix() - 10), "provider": "openai-codex", "model": "gpt-6-luna",
		"upstream_model": "cx/gpt-6-luna", "status": float64(200), "usage_known": true, "in_tok": float64(100),
		"out_tok": float64(50), "cached_tok": float64(40), "cost_usd": 0.0123, "cost_status": "known",
		"effort": "medium", "effort_requested": "xhigh", "effort_src": "config", "fast": true,
		"fast_requested": true, "fast_confirmed": false, "service_tier": "default"}
	d := Build([]map[string]any{old, fresh}, quota.Report{State: "fresh"}, now)

	if d.Usage.Requests != 2 || d.Usage.WithUsage != 1 {
		t.Fatalf("requests=%d with_usage=%d", d.Usage.Requests, d.Usage.WithUsage)
	}
	if d.Usage.InputTokens == nil || *d.Usage.InputTokens != 100 {
		t.Fatalf("input tokens = %v, want 100 (old row must not add a value)", d.Usage.InputTokens)
	}
	if d.Usage.CostUSD == nil || *d.Usage.CostUSD != 0.0123 {
		t.Fatalf("cost = %v", d.Usage.CostUSD)
	}
	if d.Usage.CostStatus["not_recorded"] != 1 || d.Usage.CostStatus["known"] != 1 {
		t.Fatalf("cost status = %v", d.Usage.CostStatus)
	}
	if len(d.Models) != 2 {
		t.Fatalf("models = %d, want 2 (old and new rows group apart)", len(d.Models))
	}
	if len(d.Routing) != 2 || d.Routing[0].Provider == nil || *d.Routing[0].Provider != "openai-codex" {
		t.Fatalf("routing not newest first: %+v", d.Routing)
	}
	newRow, oldRow := d.Routing[0], d.Routing[1]
	if newRow.EffortClamped == nil || !*newRow.EffortClamped {
		t.Fatalf("xhigh sent as medium must be marked clamped: %+v", newRow)
	}
	if newRow.FastConfirmed == nil || *newRow.FastConfirmed {
		t.Fatalf("fast sent but tier echoed default must be not confirmed: %+v", newRow)
	}
	if oldRow.EffortRequested != nil || oldRow.EffortClamped != nil || oldRow.UsageKnown != nil {
		t.Fatalf("old row must show unknown, not a guess: %+v", oldRow)
	}
}

func TestUnknownStaysNullNotZero(t *testing.T) {
	d := Build([]map[string]any{{"provider": "x", "status": float64(200)}}, quota.Report{}, now)
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"input_tokens":null`, `"cost_usd":null`, `"effort_requested":null`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("want %s in %s", want, b)
		}
	}
}

func TestAssetServesStylesheetAndScript(t *testing.T) {
	for path, ctype := range map[string]string{"/dashboard/style.css": "text/css", "/dashboard/app.js": "text/javascript"} {
		rec := httptest.NewRecorder()
		if !Asset(rec, path) || rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), ctype) || rec.Body.Len() == 0 {
			t.Fatalf("%s: code=%d type=%q", path, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
}

func TestAssetServesOnlyDashboardFiles(t *testing.T) {
	rec := httptest.NewRecorder()
	if Asset(rec, "/v1/responses") {
		t.Fatal("non-dashboard path must not be served here")
	}
	rec = httptest.NewRecorder()
	if !Asset(rec, "/dashboard") || rec.Code != 200 {
		t.Fatalf("dashboard page code=%d", rec.Code)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Fatalf("csp = %q", csp)
	}
	if !strings.Contains(rec.Body.String(), "/dashboard/app.js") {
		t.Fatal("page must load the script from the same origin")
	}
}
