package quota

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LuuKhoaHoc/router-mux/internal/experimental"
	"github.com/LuuKhoaHoc/router-mux/internal/paths"
)

// fakeJWT builds an unsigned token whose payload carries exp; jwtExp reads only the payload.
func fakeJWT(exp int64) string {
	enc := base64.RawURLEncoding.EncodeToString
	payload, _ := json.Marshal(map[string]any{"exp": exp})
	return enc([]byte(`{"alg":"none"}`)) + "." + enc(payload) + ".sig"
}

// useCodexLogin points the Codex login at a temp auth file and the usage URL at a fake server.
func useCodexLogin(t *testing.T, exp int64, h http.HandlerFunc) {
	t.Helper()
	dir := t.TempDir()
	auth := filepath.Join(dir, "auth.json")
	body := fmt.Sprintf(`{"tokens":{"access_token":%q,"account_id":"acct_test","refresh_token":"unused"}}`, fakeJWT(exp))
	if err := os.WriteFile(auth, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	experimental.ConfigureCodex(auth)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	old := UsageURL
	UsageURL = srv.URL + "/backend-api/wham/usage"
	t.Cleanup(func() { UsageURL = old })
}

func readOne(t *testing.T) Entry {
	t.Helper()
	e := Entry{Provider: "openai-codex", Kind: "codex-login", Windows: []Window{}}
	readCodex(context.Background(), &e)
	return e
}

func TestReadCodexOK(t *testing.T) {
	reset := time.Now().Add(2 * time.Hour).Unix()
	useCodexLogin(t, time.Now().Add(24*time.Hour).Unix(), func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); !strings.HasPrefix(got, "Bearer ") || r.Header.Get("chatgpt-account-id") != "acct_test" {
			t.Errorf("missing auth headers: %q", got)
		}
		fmt.Fprintf(w, `{"plan_type":"plus","rate_limit":{"allowed":true,"limit_reached":false,
			"primary_window":{"used_percent":12,"limit_window_seconds":18000,"reset_at":%d},
			"secondary_window":{"used_percent":40,"limit_window_seconds":604800,"reset_at":%d}},
			"credits":{"has_credits":false,"unlimited":false}}`, reset, reset)
	})
	e := readOne(t)
	if e.Status != "ok" || e.Plan != "plus" {
		t.Fatalf("status=%q plan=%q detail=%q", e.Status, e.Plan, e.Detail)
	}
	if len(e.Windows) != 2 || e.Windows[0].Name != "5h" || e.Windows[0].UsedPercent != 12 || e.Windows[1].Name != "7d" || e.Windows[1].UsedPercent != 40 {
		t.Fatalf("windows = %+v", e.Windows)
	}
	if e.Windows[0].ResetsAt != time.Unix(reset, 0).Format(time.RFC3339) {
		t.Fatalf("resets_at = %q", e.Windows[0].ResetsAt)
	}
	if e.Credits == nil || e.Credits.HasCredits {
		t.Fatalf("credits = %+v", e.Credits)
	}
}

func TestReadCodexLimited(t *testing.T) {
	useCodexLogin(t, time.Now().Add(24*time.Hour).Unix(), func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"plan_type":"team","rate_limit":{"allowed":false,"limit_reached":true,"primary_window":{"used_percent":100,"limit_window_seconds":18000,"reset_at":0}}}`)
	})
	if e := readOne(t); e.Status != "limited" || e.Plan != "team" {
		t.Fatalf("status=%q plan=%q", e.Status, e.Plan)
	}
}

func TestReadCodexRejectedAndBroken(t *testing.T) {
	useCodexLogin(t, time.Now().Add(24*time.Hour).Unix(), func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(401) })
	if e := readOne(t); e.Status != "unauthorized" {
		t.Fatalf("401 gave status %q", e.Status)
	}
	useCodexLogin(t, time.Now().Add(24*time.Hour).Unix(), func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
	if e := readOne(t); e.Status != "error" || !strings.Contains(e.Detail, "500") {
		t.Fatalf("500 gave status %q detail %q", e.Status, e.Detail)
	}
	useCodexLogin(t, time.Now().Add(24*time.Hour).Unix(), func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `<html>`) })
	if e := readOne(t); e.Status != "error" {
		t.Fatalf("non-JSON gave status %q", e.Status)
	}
}

func TestReadCodexExpiredNeverCallsOut(t *testing.T) {
	useCodexLogin(t, time.Now().Add(-time.Hour).Unix(), func(w http.ResponseWriter, _ *http.Request) {
		t.Error("an expired token must not reach the network")
	})
	if e := readOne(t); e.Status != "expired" || !strings.Contains(e.Detail, "codex") {
		t.Fatalf("status=%q detail=%q", e.Status, e.Detail)
	}
}

func TestWindowLabel(t *testing.T) {
	cases := map[int]string{0: "window", 1800: "30m", 18000: "5h", 604800: "7d"}
	for sec, want := range cases {
		if got := windowLabel(sec); got != want {
			t.Errorf("windowLabel(%d) = %q, want %q", sec, got, want)
		}
	}
}

func TestObserveCountsLimitHits(t *testing.T) {
	rows := []map[string]any{
		{"provider": "a", "status": 200.0},
		{"provider": "a", "status": 429.0, "ts": 100.0},
		{"provider": "a", "status": 402.0, "ts": 200.0},
		{"provider": "a", "status": 500.0, "ts": 50.0},
		{"provider": "b", "status": 200.0},
		{"status": 200.0}, // no provider: skipped
	}
	got := observe(rows)
	a := got["a"]
	if a.Requests24h != 4 || a.Errors24h != 3 || a.LimitHits24h != 2 {
		t.Fatalf("a = %+v", a)
	}
	if a.LastLimitHitAt != time.Unix(200, 0).Format(time.RFC3339) {
		t.Fatalf("last limit hit = %q", a.LastLimitHitAt)
	}
	if got["b"].Requests24h != 1 || len(got) != 2 {
		t.Fatalf("observed = %+v", got)
	}
}

func TestCollectJoinsLedgerForProviderWithoutPlanEndpoint(t *testing.T) {
	t.Setenv("ROUTER_MUX_HOME", t.TempDir())
	ledgerFile := paths.LedgerFile()
	if err := os.MkdirAll(filepath.Dir(ledgerFile), 0o755); err != nil {
		t.Fatal(err)
	}
	now := float64(time.Now().Unix())
	lines := fmt.Sprintf("{\"ts\":%f,\"provider\":\"aleam\",\"status\":200}\n{\"ts\":%f,\"provider\":\"aleam\",\"status\":402}\n", now, now)
	if err := os.WriteFile(ledgerFile, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	rep := Collect(context.Background(), []Target{{Name: "aleam", Kind: "openai"}})
	if len(rep.Providers) != 1 {
		t.Fatalf("providers = %d", len(rep.Providers))
	}
	e := rep.Providers[0]
	if e.Status != "no_quota_api" || e.Windows == nil || e.Observed.Requests24h != 2 || e.Observed.LimitHits24h != 1 {
		t.Fatalf("entry = %+v", e)
	}
}

func TestCollectClearsDetailWhenReaderSucceeds(t *testing.T) {
	t.Setenv("ROUTER_MUX_HOME", t.TempDir())
	readers["test-plan"] = func(_ context.Context, e *Entry) { e.Status = "ok" }
	t.Cleanup(func() { delete(readers, "test-plan") })
	rep := Collect(context.Background(), []Target{{Name: "p", Kind: "test-plan"}})
	if e := rep.Providers[0]; e.Status != "ok" || e.Detail != "" {
		t.Fatalf("entry = %+v; want ok with empty detail", e)
	}
}

func resetStore(t *testing.T) {
	t.Helper()
	t.Setenv("ROUTER_MUX_HOME", t.TempDir())
	store.Lock()
	store.rep, store.key, store.has = Report{}, "", false
	store.Unlock()
}

func waitIdle(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		store.Lock()
		busy := store.refreshing
		store.Unlock()
		if !busy {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("background refresh did not finish")
}

func TestSnapshotStartsEmptyThenFills(t *testing.T) {
	resetStore(t)
	targets := []Target{{Name: "x", Kind: "openai"}}
	if rep := Snapshot(targets); rep.State != "none" || len(rep.Providers) != 0 {
		t.Fatalf("first call must return empty at once: %+v", rep)
	}
	waitIdle(t)
	if rep := Snapshot(targets); rep.State != "fresh" || len(rep.Providers) != 1 {
		t.Fatalf("after refresh: %+v", rep)
	}
}

func TestSnapshotNeverWaitsForUpstream(t *testing.T) {
	resetStore(t)
	oldT := refreshTimeout
	refreshTimeout = 50 * time.Millisecond
	t.Cleanup(func() { refreshTimeout = oldT })
	readers["test-hang"] = func(ctx context.Context, e *Entry) {
		<-ctx.Done()
		e.Status, e.Detail = "error", "timed out"
	}
	t.Cleanup(func() { delete(readers, "test-hang") })
	targets := []Target{{Name: "h", Kind: "test-hang"}}
	t0 := time.Now()
	_ = Snapshot(targets)
	if d := time.Since(t0); d > 100*time.Millisecond {
		t.Fatalf("Snapshot blocked for %v", d)
	}
	waitIdle(t)
	if e := Snapshot(targets).Providers[0]; e.Status != "error" {
		t.Fatalf("entry = %+v", e)
	}
}

func TestKeepLastGoodLabelsStale(t *testing.T) {
	prev := Report{Providers: []Entry{{Provider: "p", Status: "ok", Plan: "pro", ReadAt: "T0", Freshness: "fresh"}}}
	cur := Report{Providers: []Entry{{Provider: "p", Status: "error", Detail: "timed out"}}}
	got := keepLastGood(prev, cur).Providers[0]
	if got.Status != "ok" || got.Plan != "pro" || got.Freshness != "stale" || got.ReadAt != "T0" || got.Detail == "" {
		t.Fatalf("got %+v", got)
	}
}

func TestClaudeLoginStates(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, claudeFixture) }))
	t.Cleanup(srv.Close)
	oldURL := ClaudeUsageURL
	ClaudeUsageURL = srv.URL
	t.Cleanup(func() { ClaudeUsageURL = oldURL })
	check := func(body string, want string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		if body == "" {
			_ = os.Remove(filepath.Join(home, ".claude", ".credentials.json"))
		} else if err := os.WriteFile(filepath.Join(home, ".claude", ".credentials.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		e := Entry{}
		readClaude(context.Background(), &e)
		if e.Status != want {
			t.Fatalf("status = %q, want %q (detail %q)", e.Status, want, e.Detail)
		}
	}
	future := time.Now().Add(time.Hour).UnixMilli()
	past := time.Now().Add(-time.Hour).UnixMilli()
	check("", "unavailable")
	check(`{"claudeAiOauth":{"accessToken":"t","expiresAt":`+fmt.Sprint(future)+`}}`, "ok")
	check(`{"claudeAiOauth":{"accessToken":"t","expiresAt":`+fmt.Sprint(past)+`}}`, "expired")
	check(`{"claudeAiOauth":{}}`, "unavailable")
}
