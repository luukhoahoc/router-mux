package quota

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// claudeFixture follows the field contract 9Router's parser reads from the usage endpoint (five_hour, seven_day,
// seven_day_<model>, limits[] weekly_scoped). It is a contract fixture, not a captured live response: the local Claude
// Code token has been expired since 2026-12-05, so no live call has been made.
const claudeFixture = `{
  "five_hour": {"utilization": 37.5, "resets_at": "2026-12-21T04:00:00.000000+00:00"},
  "seven_day": {"utilization": 12, "resets_at": "2026-12-26T00:00:00Z"},
  "seven_day_opus": {"utilization": 80, "resets_at": "2026-12-26T00:00:00Z"},
  "seven_day_sonnet": null,
  "limits": [
    {"kind": "weekly_scoped", "scope": {"model": {"display_name": "Sonnet"}}, "percent": 55, "resets_at": "2026-12-26T00:00:00Z"},
    {"kind": "session", "scope": {"model": {"display_name": "X"}}, "percent": 99, "resets_at": "2026-12-21T04:00:00Z"}
  ]
}`

func TestParseClaudeUsageWindows(t *testing.T) {
	wins, err := parseClaudeUsage([]byte(claudeFixture))
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		name string
		sec  int
		used float64
	}{{"5h", 18000, 37.5}, {"7d", 604800, 12}, {"7d opus", 604800, 80}, {"7d sonnet", 604800, 55}}
	if len(wins) != len(want) {
		t.Fatalf("got %d windows: %+v", len(wins), wins)
	}
	for i, w := range want {
		if wins[i].Name != w.name || wins[i].WindowSeconds != w.sec || wins[i].UsedPercent != w.used {
			t.Fatalf("window %d = %+v, want %+v", i, wins[i], w)
		}
	}
	if wins[0].ResetsAt != "2026-12-21T04:00:00Z" {
		t.Fatalf("resets_at = %q", wins[0].ResetsAt)
	}
}

func TestParseClaudeUsageClampsAndSkipsUnknown(t *testing.T) {
	wins, err := parseClaudeUsage([]byte(`{"five_hour":{"utilization":140,"resets_at":"not-a-date"},"seven_day":{"resets_at":"x"},"weird":{"utilization":5}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(wins) != 1 || wins[0].UsedPercent != 100 || wins[0].ResetsAt != "" {
		t.Fatalf("windows = %+v", wins)
	}
}

// useClaudeLogin writes a valid-looking Claude Code login under a temp HOME and points the usage URL at handler.
func useClaudeLogin(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"claudeAiOauth":{"accessToken":"tok_test","expiresAt":%d}}`, time.Now().Add(time.Hour).UnixMilli())
	if err := os.WriteFile(filepath.Join(home, ".claude", ".credentials.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	old := ClaudeUsageURL
	ClaudeUsageURL = srv.URL
	t.Cleanup(func() { ClaudeUsageURL = old })
}

func readClaudeOne(t *testing.T) Entry {
	t.Helper()
	e := Entry{Provider: "claude", Kind: "claude-oauth", Windows: []Window{}}
	readClaude(context.Background(), &e)
	return e
}

func TestReadClaudeUsageSendsCLIHeaders(t *testing.T) {
	useClaudeLogin(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok_test" ||
			r.Header.Get("anthropic-beta") != "oauth-2025-04-20" ||
			r.Header.Get("anthropic-version") != "2023-06-01" ||
			!strings.HasPrefix(r.Header.Get("User-Agent"), "claude-cli/") {
			t.Errorf("headers = %v", r.Header)
		}
		fmt.Fprint(w, claudeFixture)
	})
	if e := readClaudeOne(t); e.Status != "ok" || len(e.Windows) != 4 {
		t.Fatalf("status=%q windows=%d detail=%q", e.Status, len(e.Windows), e.Detail)
	}
}

func TestReadClaudeUsageLimitedWhenAnyWindowFull(t *testing.T) {
	useClaudeLogin(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"five_hour":{"utilization":100,"resets_at":"2026-12-21T04:00:00Z"}}`)
	})
	if e := readClaudeOne(t); e.Status != "limited" {
		t.Fatalf("status = %q", e.Status)
	}
}

func TestReadClaudeUsageRejectedAndBroken(t *testing.T) {
	useClaudeLogin(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(401) })
	if e := readClaudeOne(t); e.Status != "unauthorized" {
		t.Fatalf("401 gave %q", e.Status)
	}
	useClaudeLogin(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(429) })
	if e := readClaudeOne(t); e.Status != "error" || !strings.Contains(e.Detail, "429") {
		t.Fatalf("429 gave %q %q", e.Status, e.Detail)
	}
	useClaudeLogin(t, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{}`) })
	if e := readClaudeOne(t); e.Status != "error" {
		t.Fatalf("empty object gave %q", e.Status)
	}
}

// ompFixtureDB builds omp's agent store with the given auth_credentials rows, through the same sqlite3 CLI the code reads with.
func ompFixtureDB(t *testing.T, home string, rows ...string) {
	t.Helper()
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 CLI not installed")
	}
	dir := filepath.Join(home, ".omp", "agent")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	schema := "create table auth_credentials (id integer primary key, provider text, credential_type text, data text, disabled_cause text, updated_at integer);\n"
	cmd := exec.Command("sqlite3", filepath.Join(dir, "agent.db"))
	cmd.Stdin = strings.NewReader(schema + strings.Join(rows, "\n"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture sqlite3: %v: %s", err, out)
	}
}

// ompRow is one anthropic OAuth row in omp's format. disabled is the disabled_cause text, or "" for none.
func ompRow(token string, expires time.Time, disabled string, updatedAt int) string {
	cause := "NULL"
	if disabled != "" {
		cause = "'" + disabled + "'"
	}
	data := fmt.Sprintf(`{"access":"%s","refresh":"unused","expires":%d}`, token, expires.UnixMilli())
	return fmt.Sprintf("insert into auth_credentials (provider, credential_type, data, disabled_cause, updated_at) values ('anthropic', 'oauth', '%s', %s, %d);", data, cause, updatedAt)
}

// claudeCodeFile writes a Claude Code login under home.
func claudeCodeFile(t *testing.T, home, token string, expires time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"claudeAiOauth":{"accessToken":"%s","expiresAt":%d}}`, token, expires.UnixMilli())
	if err := os.WriteFile(filepath.Join(home, ".claude", ".credentials.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// serveClaudeUsage points the usage URL at a fake endpoint that accepts only the given bearer token.
func serveClaudeUsage(t *testing.T, token string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, claudeFixture)
	}))
	t.Cleanup(srv.Close)
	old := ClaudeUsageURL
	ClaudeUsageURL = srv.URL
	t.Cleanup(func() { ClaudeUsageURL = old })
}

func TestClaudeUsesClaudeCodeFirst(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	soon := time.Now().Add(time.Hour)
	ompFixtureDB(t, home, ompRow("tok_omp", soon, "", 100))
	claudeCodeFile(t, home, "tok_file", soon)
	serveClaudeUsage(t, "tok_file")
	if e := readClaudeOne(t); e.Status != "ok" || e.Detail != "via Claude Code login" {
		t.Fatalf("status=%q detail=%q", e.Status, e.Detail)
	}
}

func TestClaudeFallsBackToOmpWhenClaudeCodeExpired(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	soon := time.Now().Add(time.Hour)
	ompFixtureDB(t, home, ompRow("tok_omp", soon, "", 100))
	claudeCodeFile(t, home, "tok_file", time.Now().Add(-time.Hour))
	serveClaudeUsage(t, "tok_omp")
	if e := readClaudeOne(t); e.Status != "ok" || e.Detail != "via omp login" {
		t.Fatalf("status=%q detail=%q", e.Status, e.Detail)
	}
}

func TestClaudeIgnoresDisabledOmpRow(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ompFixtureDB(t, home, ompRow("tok_omp", time.Now().Add(time.Hour), "auth", 100))
	if e := readClaudeOne(t); e.Status != "unavailable" {
		t.Fatalf("status=%q detail=%q", e.Status, e.Detail)
	}
}

func TestClaudeReportsExpiredWhenEveryLoginExpired(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	past := time.Now().Add(-time.Hour)
	ompFixtureDB(t, home, ompRow("tok_omp", past, "", 100))
	claudeCodeFile(t, home, "tok_file", past)
	e := readClaudeOne(t)
	if e.Status != "expired" || !strings.Contains(e.Detail, "omp login expired") || !strings.Contains(e.Detail, "Claude Code login expired") {
		t.Fatalf("status=%q detail=%q", e.Status, e.Detail)
	}
}

func TestClaudeOmpNeedsSqlite3CLI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ompFixtureDB(t, home, ompRow("tok_omp", time.Now().Add(time.Hour), "", 100))
	t.Setenv("PATH", "")
	if e := readClaudeOne(t); e.Status != "unavailable" || !strings.Contains(e.Detail, "sqlite3 CLI not found") {
		t.Fatalf("status=%q detail=%q", e.Status, e.Detail)
	}
}
