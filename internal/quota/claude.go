package quota

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/LuuKhoaHoc/router-mux/internal/httpx"
	"github.com/LuuKhoaHoc/router-mux/internal/paths"
)

// ClaudeUsageURL is the Claude Code OAuth usage endpoint, the one 9Router's dashboard reads per connection. A var so the
// tests can point it at a fake server.
var ClaudeUsageURL = "https://api.anthropic.com/api/oauth/usage?cedar_ember=1"

// The headers Claude Code sends to this endpoint (9Router copies them from the same CLI release).
const (
	claudeBeta    = "oauth-2025-04-20"
	claudeVersion = "2023-06-01"
	claudeUA      = "claude-cli/2.1.337 (external, cli)"
)

// claudeLogin is one Claude OAuth login that a usage read can use.
type claudeLogin struct {
	source  string
	token   string
	expires time.Time
}

// readClaude asks the Claude usage endpoint with the first usable login: the Claude Code file first, then omp's login as
// a fallback. An expired login is skipped without a network call. No token is ever refreshed here: a refresh rotates the
// refresh token and would log that harness out.
func readClaude(ctx context.Context, e *Entry) {
	var expired, missing []string
	loaders := []func() (claudeLogin, error){
		claudeCodeLogin,
		func() (claudeLogin, error) { return ompClaudeLogin(ctx) },
	}
	for _, load := range loaders {
		l, err := load()
		if err != nil {
			missing = append(missing, err.Error())
			continue
		}
		if time.Until(l.expires) < time.Minute {
			expired = append(expired, fmt.Sprintf("%s login expired at %s", l.source, l.expires.Format(time.RFC3339)))
			continue
		}
		readClaudeUsage(ctx, l.token, e)
		if e.Status == "ok" || e.Status == "limited" {
			e.Detail = "via " + l.source + " login"
		}
		return
	}
	if len(expired) > 0 {
		e.Status = "expired"
		e.Detail = strings.Join(expired, "; ") + ": use that harness once to refresh it"
		return
	}
	e.Status, e.Detail = "unavailable", strings.Join(missing, "; ")
}

// ompClaudeLogin reads the newest Claude OAuth row from omp's agent store, read-only. The sqlite3 CLI does the read, so
// router-mux links no SQLite driver; without the CLI this source reports that instead.
func ompClaudeLogin(ctx context.Context) (claudeLogin, error) {
	db := paths.Expand("~/.omp/agent/agent.db")
	if _, err := os.Stat(db); err != nil {
		return claudeLogin{}, errors.New("no omp login found")
	}
	qctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(qctx, "sqlite3", "-readonly", "-json", db,
		"select data from auth_credentials where provider = 'anthropic' and credential_type = 'oauth' and disabled_cause is null order by updated_at desc limit 1").Output()
	if errors.Is(err, exec.ErrNotFound) {
		return claudeLogin{}, errors.New("sqlite3 CLI not found, so the omp login cannot be read")
	}
	if err != nil {
		return claudeLogin{}, errors.New("omp login store could not be read")
	}
	var rows []struct {
		Data string `json:"data"`
	}
	if s := strings.TrimSpace(string(out)); s != "" && json.Unmarshal([]byte(s), &rows) != nil {
		return claudeLogin{}, errors.New("omp login store returned unexpected output")
	}
	if len(rows) == 0 {
		return claudeLogin{}, errors.New("no omp login found")
	}
	var cred struct {
		Access  string  `json:"access"`
		Expires float64 `json:"expires"`
	}
	if json.Unmarshal([]byte(rows[0].Data), &cred) != nil || cred.Access == "" {
		return claudeLogin{}, errors.New("omp login has no usable token")
	}
	return claudeLogin{source: "omp", token: cred.Access, expires: time.UnixMilli(int64(cred.Expires))}, nil
}

// claudeCodeLogin reads the login Claude Code keeps in ~/.claude/.credentials.json.
func claudeCodeLogin() (claudeLogin, error) {
	noLogin := errors.New("no Claude Code login found: sign in with `claude` once")
	b, err := os.ReadFile(paths.Expand("~/.claude/.credentials.json"))
	if err != nil {
		return claudeLogin{}, noLogin
	}
	var creds struct {
		ClaudeAiOauth *struct {
			AccessToken string  `json:"accessToken"`
			ExpiresAt   float64 `json:"expiresAt"`
		} `json:"claudeAiOauth"`
	}
	if json.Unmarshal(b, &creds) != nil || creds.ClaudeAiOauth == nil || creds.ClaudeAiOauth.AccessToken == "" {
		return claudeLogin{}, noLogin
	}
	return claudeLogin{
		source:  "Claude Code",
		token:   creds.ClaudeAiOauth.AccessToken,
		expires: time.UnixMilli(int64(creds.ClaudeAiOauth.ExpiresAt)),
	}, nil
}

func readClaudeUsage(ctx context.Context, token string, e *Entry) {
	resp, cancel, err := httpx.Do(ctx, nil, "GET", ClaudeUsageURL, nil, map[string]string{
		"Authorization": "Bearer " + token, "anthropic-beta": claudeBeta,
		"anthropic-version": claudeVersion, "User-Agent": claudeUA}, 15*time.Second)
	if err != nil {
		e.Status, e.Detail = "unavailable", "usage endpoint unreachable"
		return
	}
	defer cancel()
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == 401 || resp.StatusCode == 403:
		e.Status, e.Detail = "unauthorized", fmt.Sprintf("HTTP %d: the Claude Code login was rejected; run `claude` once", resp.StatusCode)
		return
	case resp.StatusCode >= 400:
		e.Status, e.Detail = "error", fmt.Sprintf("HTTP %d from the usage endpoint", resp.StatusCode)
		return
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		e.Status, e.Detail = "error", "usage response could not be read"
		return
	}
	wins, err := parseClaudeUsage(body)
	if err != nil {
		e.Status, e.Detail = "error", err.Error()
		return
	}
	if len(wins) == 0 {
		e.Status, e.Detail = "error", "usage response had no recognised windows"
		return
	}
	e.Windows = wins
	e.Status = "ok"
	for _, w := range wins {
		if w.UsedPercent >= 100 {
			e.Status = "limited"
		}
	}
}

// parseClaudeUsage maps the usage JSON to windows the way 9Router does: five_hour is the 5h session, seven_day is the 7d
// weekly, seven_day_<model> is a per-model weekly, and limits[] with kind weekly_scoped adds model weeklies by display name.
func parseClaudeUsage(body []byte) ([]Window, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("usage response is not the expected JSON")
	}
	var wins []Window
	add := func(name string, sec int, lim *claudeLimit) {
		if lim == nil || lim.Utilization == nil {
			return
		}
		used := *lim.Utilization
		if used < 0 {
			used = 0
		}
		if used > 100 {
			used = 100
		}
		wins = append(wins, Window{Name: name, UsedPercent: used, WindowSeconds: sec, ResetsAt: normalizeRFC3339(lim.ResetsAt)})
	}
	for _, key := range claudeKeys(raw) {
		var lim claudeLimit
		if json.Unmarshal(raw[key], &lim) != nil {
			continue
		}
		switch {
		case key == "five_hour":
			add("5h", 5*3600, &lim)
		case key == "seven_day":
			add("7d", 7*86400, &lim)
		case strings.HasPrefix(key, "seven_day_"):
			add("7d "+strings.TrimPrefix(key, "seven_day_"), 7*86400, &lim)
		}
	}
	var extra struct {
		Limits []struct {
			Kind  string `json:"kind"`
			Scope struct {
				Model struct {
					DisplayName string `json:"display_name"`
				} `json:"model"`
			} `json:"scope"`
			Percent  *float64 `json:"percent"`
			ResetsAt string   `json:"resets_at"`
		} `json:"limits"`
	}
	if json.Unmarshal(body, &extra) == nil {
		for _, l := range extra.Limits {
			name := strings.ToLower(strings.TrimSpace(l.Scope.Model.DisplayName))
			if l.Kind != "weekly_scoped" || name == "" || l.Percent == nil {
				continue
			}
			add("7d "+name, 7*86400, &claudeLimit{Utilization: l.Percent, ResetsAt: l.ResetsAt})
		}
	}
	return wins, nil
}

type claudeLimit struct {
	Utilization *float64 `json:"utilization"`
	ResetsAt    string   `json:"resets_at"`
}

// claudeKeys orders the window keys: five_hour and seven_day first, the rest sorted, so the output is stable.
func claudeKeys(raw map[string]json.RawMessage) []string {
	var rest []string
	for k := range raw {
		if k != "five_hour" && k != "seven_day" {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	keys := []string{"five_hour", "seven_day"}
	return append(keys, rest...)
}

func normalizeRFC3339(s string) string {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return ""
	}
	return t.Format(time.RFC3339)
}
