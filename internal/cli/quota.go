package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/LuuKhoaHoc/router-mux/internal/providers"
	"github.com/LuuKhoaHoc/router-mux/internal/quota"
)

// cmdQuota prints each provider's plan windows (where its login exposes them) and its last-24-hour usage from the ledger.
func cmdQuota(c *ctx, args []string) int {
	p, rc, done := c.parse(spec{name: "quota", bools: []string{"json"}}, args)
	if done {
		return rc
	}
	cfg, ok := c.needCfg()
	if !ok {
		return 2
	}
	rep := quota.Collect(context.Background(), quota.Targets(providers.Build(cfg)))
	if p.bools["json"] {
		b, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			c.errf("error: %v", err)
			return 1
		}
		c.outf("%s", b)
		return 0
	}
	c.outf("%s %s %s %s %s %s", padR("PROVIDER", 16), padR("KIND", 13), padR("STATUS", 13), padR("PLAN", 8), padR("WINDOWS", 44), "LAST 24H")
	for _, e := range rep.Providers {
		c.outf("%s %s %s %s %s %s", padR(e.Provider, 16), padR(e.Kind, 13), padR(e.Status, 13), padR(dash(e.Plan), 8),
			padR(windowsText(e), 44), ledgerText(e))
	}
	for _, e := range rep.Providers {
		if e.Detail != "" && e.Status != "ok" && e.Status != "no_quota_api" {
			c.outf("  %s: %s", e.Provider, e.Detail)
		}
	}
	return 0
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func windowsText(e quota.Entry) string {
	if len(e.Windows) == 0 {
		return "-"
	}
	parts := make([]string, 0, len(e.Windows))
	for _, w := range e.Windows {
		parts = append(parts, fmt.Sprintf("%s %.0f%% reset %s", w.Name, w.UsedPercent, shortTime(w.ResetsAt)))
	}
	return strings.Join(parts, " · ")
}

func ledgerText(e quota.Entry) string {
	s := fmt.Sprintf("%d req, %d err", e.Observed.Requests24h, e.Observed.Errors24h)
	if e.Observed.LimitHits24h > 0 {
		s += fmt.Sprintf(", %d limit hit (last %s)", e.Observed.LimitHits24h, shortTime(e.Observed.LastLimitHitAt))
	}
	return s
}

func shortTime(rfc string) string {
	t, err := time.Parse(time.RFC3339, rfc)
	if err != nil {
		return "-"
	}
	return t.Local().Format("02/01 15:04")
}
