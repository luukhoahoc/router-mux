package chatbridge

import (
	"strings"
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

func TestNormalizeAgentMessages(t *testing.T) {
	const in = `{"input":[{"type":"message","role":"user","content":"hi"},{"type":"agent_message","author":"/root","content":[{"type":"input_text","text":"Payload:"},{"type":"encrypted_content","encrypted_content":"do the task"}]},{"type":"agent_message","content":[{"type":"encrypted_content","encrypted_content":"gAAAAsecret"}]}]}`
	for _, c := range []struct {
		asMessage bool
		n         int
		want      []string
		gone      string
	}{
		{false, 1, []string{`"type":"agent_message"`, `{"type":"input_text","text":"do the task"}`, `"encrypted_content":"gAAAAsecret"`}, `"encrypted_content":"do the task"`},
		{true, 2, []string{`{"type":"message","role":"user","content":[{"type":"input_text","text":"Payload:"},{"type":"input_text","text":"do the task"}]}`, unreadable}, "agent_message"},
	} {
		j, err := jsonx.ParseObject([]byte(in))
		if err != nil {
			t.Fatal(err)
		}
		if n := NormalizeAgentMessages(j, c.asMessage); n != c.n {
			t.Fatalf("asMessage=%v: changed %d, want %d", c.asMessage, n, c.n)
		}
		got := string(jsonx.MustMarshal(j))
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("asMessage=%v: missing %s in %s", c.asMessage, w, got)
			}
		}
		if strings.Contains(got, c.gone) {
			t.Errorf("asMessage=%v: still has %s", c.asMessage, c.gone)
		}
	}
}
