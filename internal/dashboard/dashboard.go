// Package dashboard turns ledger rows and a quota snapshot into the read-only local view. It sees no prompts, responses
// or headers, because the ledger never stored them. A value the ledger does not hold stays nil and shows as "chưa biết".
package dashboard

import (
	"embed"
	"net/http"
	"sort"
	"time"

	"github.com/LuuKhoaHoc/router-mux/internal/ledger"
	"github.com/LuuKhoaHoc/router-mux/internal/paths"
	"github.com/LuuKhoaHoc/router-mux/internal/quota"
)

//go:embed static
var static embed.FS

const (
	window     = 24 * time.Hour
	routingMax = 50
)

// Data is the JSON the page renders.
type Data struct {
	GeneratedAt string       `json:"generated_at"`
	Window      string       `json:"window"`
	Usage       Usage        `json:"usage"`
	Models      []ModelRow   `json:"models"`
	Routing     []RouteRow   `json:"routing"`
	Quota       quota.Report `json:"quota"`
}

// Usage totals the window. Token and cost sums cover only the rows that recorded a value; WithUsage and CostStatus say
// how many rows that is. CostStatus counts known, unknown_usage, unknown_price, unpriced and not_recorded (rows written
// before the field existed).
type Usage struct {
	Requests     int            `json:"requests"`
	WithUsage    int            `json:"requests_with_usage"`
	InputTokens  *int64         `json:"input_tokens"`
	OutputTokens *int64         `json:"output_tokens"`
	CachedTokens *int64         `json:"cached_tokens"`
	CostUSD      *float64       `json:"cost_usd"`
	CostStatus   map[string]int `json:"cost_status"`
}

// ModelRow groups usage by provider, the model the client asked for, and the model the router sent upstream.
type ModelRow struct {
	Provider      string   `json:"provider"`
	Model         string   `json:"model"`
	UpstreamModel string   `json:"upstream_model"`
	Requests      int      `json:"requests"`
	WithUsage     int      `json:"requests_with_usage"`
	InputTokens   *int64   `json:"input_tokens"`
	OutputTokens  *int64   `json:"output_tokens"`
	CachedTokens  *int64   `json:"cached_tokens"`
	CostUSD       *float64 `json:"cost_usd"`
}

// RouteRow is one request: what the client asked for and what the router sent upstream.
// EffortClamped is set only when both the request and the sent level are known.
type RouteRow struct {
	Time            string   `json:"time"`
	Provider        *string  `json:"provider"`
	Model           *string  `json:"model"`
	UpstreamModel   *string  `json:"upstream_model"`
	Client          *string  `json:"client"`
	Endpoint        *string  `json:"endpoint"`
	Status          *float64 `json:"status"`
	EffortRequested *string  `json:"effort_requested"`
	EffortSent      *string  `json:"effort_sent"`
	EffortSource    *string  `json:"effort_source"`
	EffortClamped   *bool    `json:"effort_clamped"`
	FastRequested   *bool    `json:"fast_requested"`
	FastSent        *bool    `json:"fast_sent"`
	FastConfirmed   *bool    `json:"fast_confirmed"`
	ServiceTier     *string  `json:"service_tier"`
	UsageKnown      *bool    `json:"usage_known"`
}

// Rows returns ledger rows from the last 24 hours, read from the current file and its rotated copy. Rows written before
// a field existed simply lack it.
func Rows(now time.Time) []map[string]any {
	since := float64(now.Add(-window).UnixNano()) / 1e9
	rows := ledger.Read(since, "")
	return append(rows, ledger.Read(since, paths.LedgerFile()+".1")...)
}

// Build aggregates rows and attaches the quota snapshot. It reads only and never writes.
func Build(rows []map[string]any, rep quota.Report, now time.Time) Data {
	d := Data{GeneratedAt: now.Format(time.RFC3339), Window: "24h", Quota: rep, Models: []ModelRow{}, Routing: []RouteRow{}}
	type group struct {
		row ModelRow
		t   tally
	}
	var total tally
	groups := map[string]*group{}
	statuses := map[string]int{}
	for _, r := range rows {
		if text(r, "provider") == "" {
			continue // healthz probes and errors before routing are not traffic; the routing table still lists them
		}
		total.add(r)
		s := text(r, "cost_status")
		if s == "" {
			s = "not_recorded"
		}
		statuses[s]++
		p, m, u := text(r, "provider"), text(r, "model"), text(r, "upstream_model")
		k := p + "\x00" + m + "\x00" + u
		g := groups[k]
		if g == nil {
			g = &group{row: ModelRow{Provider: p, Model: m, UpstreamModel: u}}
			groups[k] = g
		}
		g.t.add(r)
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		g := groups[k]
		g.row.Requests, g.row.WithUsage = g.t.requests, g.t.withUsage
		g.row.InputTokens, g.row.OutputTokens, g.row.CachedTokens = g.t.tokens()
		g.row.CostUSD = g.t.cost()
		d.Models = append(d.Models, g.row)
	}
	d.Usage = Usage{Requests: total.requests, WithUsage: total.withUsage, CostStatus: statuses}
	d.Usage.InputTokens, d.Usage.OutputTokens, d.Usage.CachedTokens = total.tokens()
	d.Usage.CostUSD = total.cost()

	sorted := append([]map[string]any(nil), rows...)
	sort.SliceStable(sorted, func(i, j int) bool { return numOf(sorted[i], "ts") > numOf(sorted[j], "ts") })
	if len(sorted) > routingMax {
		sorted = sorted[:routingMax]
	}
	for _, r := range sorted {
		d.Routing = append(d.Routing, route(r))
	}
	return d
}

// tally sums one group. A sum has a value only when at least one row recorded that field.
type tally struct {
	requests, withUsage, costRows int
	in, out, cached               int64
	hasIn, hasOut, hasCached      bool
	sumCost                       float64
	hasCost                       bool
}

func (t *tally) add(r map[string]any) {
	t.requests++
	if known, ok := flagOf(r, "usage_known"); ok && known {
		t.withUsage++
	}
	if v, ok := numberOf(r, "in_tok"); ok {
		t.in, t.hasIn = t.in+int64(v), true
	}
	if v, ok := numberOf(r, "out_tok"); ok {
		t.out, t.hasOut = t.out+int64(v), true
	}
	if v, ok := numberOf(r, "cached_tok"); ok {
		t.cached, t.hasCached = t.cached+int64(v), true
	}
	if text(r, "cost_status") == "known" {
		if v, ok := numberOf(r, "cost_usd"); ok {
			t.sumCost, t.hasCost = t.sumCost+v, true
			t.costRows++
		}
	}
}

func (t *tally) tokens() (in, out, cached *int64) {
	if t.hasIn {
		in = &t.in
	}
	if t.hasOut {
		out = &t.out
	}
	if t.hasCached {
		cached = &t.cached
	}
	return in, out, cached
}

func (t *tally) cost() *float64 {
	if !t.hasCost {
		return nil
	}
	c := t.sumCost
	return &c
}

func route(r map[string]any) RouteRow {
	row := RouteRow{
		Time:            stamp(numOf(r, "ts")),
		Provider:        optText(r, "provider"),
		Model:           optText(r, "model"),
		UpstreamModel:   optText(r, "upstream_model"),
		Client:          optText(r, "client"),
		Endpoint:        optText(r, "endpoint"),
		EffortRequested: optText(r, "effort_requested"),
		EffortSent:      optText(r, "effort"),
		EffortSource:    optText(r, "effort_src"),
		FastRequested:   optFlag(r, "fast_requested"),
		FastSent:        optFlag(r, "fast"),
		FastConfirmed:   optFlag(r, "fast_confirmed"),
		ServiceTier:     optText(r, "service_tier"),
		UsageKnown:      optFlag(r, "usage_known"),
	}
	if v, ok := numberOf(r, "status"); ok {
		row.Status = &v
	}
	if row.EffortRequested != nil && row.EffortSent != nil {
		clamped := *row.EffortRequested != *row.EffortSent
		row.EffortClamped = &clamped
	}
	return row
}

// Asset writes one dashboard page or script. It returns false for any other path. The pages hold no data, so they sit
// in front of the auth gate; the data endpoint does not.
func Asset(w http.ResponseWriter, path string) bool {
	name, ctype := "static/index.html", "text/html; charset=utf-8"
	switch path {
	case "/dashboard":
	case "/dashboard/app.js":
		name, ctype = "static/app.js", "text/javascript; charset=utf-8"
	case "/dashboard/style.css":
		name, ctype = "static/style.css", "text/css; charset=utf-8"
	default:
		return false
	}
	body, err := static.ReadFile(name)
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	if err != nil {
		http.Error(w, "dashboard asset missing", http.StatusInternalServerError)
		return true
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
	return true
}

func text(r map[string]any, k string) string {
	s, _ := r[k].(string)
	return s
}

func optText(r map[string]any, k string) *string {
	if s := text(r, k); s != "" {
		return &s
	}
	return nil
}

func numberOf(r map[string]any, k string) (float64, bool) {
	f, ok := r[k].(float64)
	return f, ok
}

func numOf(r map[string]any, k string) float64 {
	f, _ := numberOf(r, k)
	return f
}

func flagOf(r map[string]any, k string) (bool, bool) {
	b, ok := r[k].(bool)
	return b, ok
}

func optFlag(r map[string]any, k string) *bool {
	if b, ok := flagOf(r, k); ok {
		return &b
	}
	return nil
}

func stamp(ts float64) string {
	if ts == 0 {
		return ""
	}
	return time.Unix(int64(ts), 0).Format(time.RFC3339)
}
