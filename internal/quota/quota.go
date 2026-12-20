// Package quota reports how much headroom each configured provider has left: the plan windows a provider's own login
// exposes (read-only, a token is never refreshed here) plus what the ledger saw in the last 24 hours.
package quota

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/LuuKhoaHoc/router-mux/internal/ledger"
	"github.com/LuuKhoaHoc/router-mux/internal/providers"
)

// Target is one configured provider. Its kind decides which reader runs.
type Target struct {
	Name, Kind string
}

// Window is one rate-limit window of a plan, e.g. the 5 hour or 7 day window.
type Window struct {
	Name          string  `json:"name"`
	UsedPercent   float64 `json:"used_percent"`
	WindowSeconds int     `json:"window_seconds"`
	ResetsAt      string  `json:"resets_at,omitempty"`
}

// Credits is the account's credit state when the provider reports one.
type Credits struct {
	HasCredits bool `json:"has_credits"`
	Unlimited  bool `json:"unlimited"`
}

// Observed is what the ledger saw for this provider in the last 24 hours. No prompts, no keys.
type Observed struct {
	Requests24h    int    `json:"requests_24h"`
	Errors24h      int    `json:"errors_24h"`
	LimitHits24h   int    `json:"limit_hits_24h"`
	LastLimitHitAt string `json:"last_limit_hit_at,omitempty"`
}

// Entry is one provider. Status is ok, limited, expired, unauthorized, error, unavailable or no_quota_api.
type Entry struct {
	Provider  string   `json:"provider"`
	Kind      string   `json:"kind"`
	Status    string   `json:"status"`
	Plan      string   `json:"plan,omitempty"`
	Windows   []Window `json:"windows"`
	Credits   *Credits `json:"credits,omitempty"`
	Detail    string   `json:"detail,omitempty"`
	Observed  Observed `json:"observed"`
	ReadAt    string   `json:"read_at,omitempty"`
	Freshness string   `json:"freshness"`
}

// Report is one snapshot of every configured provider.
type Report struct {
	FetchedAt time.Time `json:"fetched_at"`
	State     string    `json:"state"`
	Providers []Entry   `json:"providers"`
}

// reader fills the provider-side fields of an Entry (Status, Plan, Windows, Credits, Detail).
type reader func(ctx context.Context, e *Entry)

// readers maps a provider kind to the reader that knows its plan endpoint. Other kinds report no_quota_api.
var readers = map[string]reader{
	"codex-login":  readCodex,
	"claude-oauth": readClaude,
}

// Targets lists the registry's providers in config order.
func Targets(reg *providers.Registry) []Target {
	var out []Target
	for _, n := range reg.Names() {
		out = append(out, Target{Name: n, Kind: reg.Get(n).Kind()})
	}
	return out
}

// Collect reads every target concurrently and joins the ledger's 24 hour usage. It never fails: a provider that cannot
// be read reports why in its Entry.
func Collect(ctx context.Context, targets []Target) Report {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	since := float64(time.Now().Add(-24*time.Hour).UnixNano()) / 1e9
	obs := observe(ledger.Read(since, ""))
	entries := make([]Entry, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		e := &entries[i]
		*e = Entry{Provider: t.Name, Kind: t.Kind, Status: "no_quota_api", Windows: []Window{}, Observed: obs[t.Name]}
		if _, ok := readers[t.Kind]; !ok {
			e.Detail = fmt.Sprintf("no plan endpoint wired for kind %q; see observed usage", t.Kind)
		}
		if rd, ok := readers[t.Kind]; ok {
			wg.Add(1)
			go func() {
				defer wg.Done()
				rd(ctx, e)
			}()
		}
	}
	wg.Wait()
	ts := time.Now()
	for i := range entries {
		entries[i].ReadAt = ts.Format(time.RFC3339)
		entries[i].Freshness = "fresh"
	}
	return Report{FetchedAt: ts, Providers: entries}
}

// observe folds ledger rows into per-provider counts. 402 and 429 count as limit hits.
func observe(rows []map[string]any) map[string]Observed {
	out := map[string]Observed{}
	last := map[string]float64{}
	for _, r := range rows {
		name, _ := r["provider"].(string)
		if name == "" {
			continue
		}
		o := out[name]
		o.Requests24h++
		status, _ := r["status"].(float64)
		if status >= 400 {
			o.Errors24h++
		}
		if status == 402 || status == 429 {
			o.LimitHits24h++
			if ts, _ := r["ts"].(float64); ts > last[name] {
				last[name] = ts
			}
		}
		out[name] = o
	}
	for name, ts := range last {
		o := out[name]
		o.LastLimitHitAt = time.Unix(int64(ts), 0).Format(time.RFC3339)
		out[name] = o
	}
	return out
}

// windowLabel names a window by its length: 5h, 7d, 30m.
func windowLabel(sec int) string {
	switch {
	case sec <= 0:
		return "window"
	case sec < 3600:
		return fmt.Sprintf("%dm", sec/60)
	case sec < 86400:
		return fmt.Sprintf("%dh", sec/3600)
	default:
		return fmt.Sprintf("%dd", sec/86400)
	}
}

func unixRFC3339(sec int64) string {
	if sec <= 0 {
		return ""
	}
	return time.Unix(sec, 0).Format(time.RFC3339)
}
