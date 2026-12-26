package claudemsg

import (
	"context"
	"strings"
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

func cacheBody(t *testing.T, u *Upstream, model, items string) string {
	t.Helper()
	u.SetLimit(model, 200000, 32000)
	j, err := jsonx.ParseObject([]byte(`{"model":"` + model + `","instructions":"base","input":[` + items + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _, err := u.ToMessages(context.Background(), j)
	if err != nil {
		t.Fatal(err)
	}
	return string(jsonx.MustMarshal(body))
}

const (
	devFirst = `{"type":"message","role":"developer","content":"first"},{"type":"message","role":"user","content":"go"}`
	callOne  = `,{"type":"function_call","call_id":"c1","name":"sh","arguments":"{}"}`
	devLate  = `,{"type":"message","role":"developer","content":"LATE"}`
	outOne   = `,{"type":"function_call_output","call_id":"c1","output":"ok"}`
	answer   = `,{"type":"message","role":"assistant","content":"done"},{"type":"message","role":"user","content":"next"}`
)

func roles(t *testing.T, body string) string {
	t.Helper()
	j, err := jsonx.ParseObject([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	var r []string
	for _, m := range j.Arr("messages") {
		r = append(r, m.(*jsonx.Object).Str("role"))
	}
	return strings.Join(r, " ")
}

// Regression: a developer message sent mid-conversation went to the top-level system field and missed the whole cache.
func TestLateDeveloperMessageKeepsPrefix(t *testing.T) {
	u := NewUpstream("http://127.0.0.1:1", nil, true)
	for name, late := range map[string]string{"after the output": callOne + outOne + devLate, "between call and output": callOne + devLate + outOne} {
		now := cacheBody(t, u, "claude-sonnet-5-6", devFirst+late)
		if got := roles(t, now); got != "user assistant user system" {
			t.Errorf("%s: roles %q", name, got)
		}
		next := cacheBody(t, u, "claude-sonnet-5-6", devFirst+late+answer)
		if got := roles(t, next); got != "user assistant user system assistant user" {
			t.Errorf("%s: next turn roles %q", name, got)
		}
		before := cacheBody(t, u, "claude-sonnet-5-6", devFirst)
		sys := func(b string) string { return b[strings.Index(b, `"system":[`):] }
		if sys(before) != sys(now) || sys(now) != sys(next) {
			t.Errorf("%s: top-level system changed", name)
		}
	}
}

func TestLateDeveloperMessageUnsupported(t *testing.T) {
	for _, c := range []struct {
		u     *Upstream
		model string
	}{{NewUpstream("http://127.0.0.1:1", nil, true), "claude-opus-4-6"}, {NewUpstream("http://127.0.0.1:1", nil, false), "claude-sonnet-5-6"}} {
		if got := roles(t, cacheBody(t, c.u, c.model, devFirst+callOne+outOne+devLate)); strings.Contains(got, "system") {
			t.Errorf("%s: roles %q", c.model, got)
		}
	}
}

func TestCacheTTL(t *testing.T) {
	u := NewUpstream("http://127.0.0.1:1", nil, true)
	if b := cacheBody(t, u, "claude-sonnet-5-6", devFirst); strings.Contains(b, `"ttl"`) {
		t.Errorf("default must not send a ttl: %s", b)
	}
	u.CacheTTL = "1h"
	b := cacheBody(t, u, "claude-sonnet-5-6", devFirst)
	if n := strings.Count(b, `"cache_control"`); n == 0 || strings.Count(b, `"ttl":"1h"`)+strings.Count(b, `"ttl": "1h"`) != n {
		t.Errorf("every marker must ask for 1h: %s", b)
	}
}
