package quota

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/LuuKhoaHoc/router-mux/internal/experimental"
	"github.com/LuuKhoaHoc/router-mux/internal/httpx"
)

// UsageURL is the ChatGPT plan usage endpoint the Codex CLI reads. A var so the tests can point it at a fake server.
var UsageURL = "https://chatgpt.com/backend-api/wham/usage"

type codexWindow struct {
	UsedPercent        float64 `json:"used_percent"`
	LimitWindowSeconds int     `json:"limit_window_seconds"`
	ResetAt            int64   `json:"reset_at"`
}

type codexUsage struct {
	PlanType  string `json:"plan_type"`
	RateLimit struct {
		Allowed      bool         `json:"allowed"`
		LimitReached bool         `json:"limit_reached"`
		Primary      *codexWindow `json:"primary_window"`
		Secondary    *codexWindow `json:"secondary_window"`
	} `json:"rate_limit"`
	Credits *struct {
		HasCredits bool `json:"has_credits"`
		Unlimited  bool `json:"unlimited"`
	} `json:"credits"`
}

// readCodex asks the ChatGPT plan endpoint with the Codex login (the same token the Codex route uses). It never refreshes
// the token: only the Codex CLI does that.
func readCodex(ctx context.Context, e *Entry) {
	token, account, err := experimental.CodexCreds()
	switch {
	case err == experimental.ErrCodexExpired:
		e.Status, e.Detail = "expired", err.Error()
		return
	case err != nil:
		e.Status, e.Detail = "unavailable", err.Error()
		return
	}
	resp, cancel, err := httpx.Do(ctx, nil, "GET", UsageURL, nil, map[string]string{
		"Authorization": "Bearer " + token, "chatgpt-account-id": account, "originator": "codex_cli_rs",
		"User-Agent": "codex_cli_rs/0.173.0"}, 15*time.Second)
	if err != nil {
		e.Status, e.Detail = "unavailable", "usage endpoint unreachable"
		return
	}
	defer cancel()
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == 401 || resp.StatusCode == 403:
		e.Status, e.Detail = "unauthorized", fmt.Sprintf("HTTP %d: the Codex login was rejected; run `codex` once", resp.StatusCode)
		return
	case resp.StatusCode >= 400:
		e.Status, e.Detail = "error", fmt.Sprintf("HTTP %d from the usage endpoint", resp.StatusCode)
		return
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		e.Status, e.Detail = "error", "usage response could not be read"
		return
	}
	var u codexUsage
	if err := json.Unmarshal(b, &u); err != nil {
		e.Status, e.Detail = "error", "usage response is not the expected JSON"
		return
	}
	e.Plan = u.PlanType
	for _, w := range []*codexWindow{u.RateLimit.Primary, u.RateLimit.Secondary} {
		if w != nil {
			e.Windows = append(e.Windows, Window{Name: windowLabel(w.LimitWindowSeconds), UsedPercent: w.UsedPercent,
				WindowSeconds: w.LimitWindowSeconds, ResetsAt: unixRFC3339(w.ResetAt)})
		}
	}
	if u.Credits != nil {
		e.Credits = &Credits{HasCredits: u.Credits.HasCredits, Unlimited: u.Credits.Unlimited}
	}
	e.Status = "ok"
	if u.RateLimit.LimitReached || !u.RateLimit.Allowed {
		e.Status = "limited"
	}
}
