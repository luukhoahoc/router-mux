package providers

import (
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

func TestNeedsWorkflowNudge(t *testing.T) {
	signal := []byte(`{"system":"x","messages":[{"role":"system","content":"Ultracode is on: optimize"}]}`)
	plain := []byte(`{"system":"x","messages":[{"role":"user","content":"hi"}]}`)
	cases := []struct {
		name  string
		model string
		body  []byte
		want  bool
	}{
		{"cx with ultracode notice", "cx/gpt-6-luna", signal, true},
		{"cx without notice", "cx/gpt-6-luna", plain, false},
		{"claude with notice", "claude-haiku-5-5", signal, false},
		{"no model", "", signal, false},
	}
	for _, c := range cases {
		if got := needsWorkflowNudge(c.model, c.body); got != c.want {
			t.Errorf("%s: needsWorkflowNudge = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAddWorkflowNudge(t *testing.T) {
	cases := []struct {
		name  string
		in    string
		want  int
		first string
	}{
		{"string system", `{"system":"be brief","messages":[]}`, 2, "be brief"},
		{"array system", `{"system":[{"type":"text","text":"be brief"}],"messages":[]}`, 2, "be brief"},
		{"no system", `{"messages":[]}`, 1, ""},
	}
	for _, c := range cases {
		j, err := jsonx.ParseObject([]byte(c.in))
		if err != nil {
			t.Fatalf("%s: parse: %v", c.name, err)
		}
		addWorkflowNudge(j)
		sys, ok := j.Val("system").([]any)
		if !ok {
			t.Fatalf("%s: system is %T, want array", c.name, j.Val("system"))
		}
		if len(sys) != c.want {
			t.Fatalf("%s: system has %d blocks, want %d", c.name, len(sys), c.want)
		}
		if c.first != "" && sys[0].(*jsonx.Object).Str("text") != c.first {
			t.Errorf("%s: first block lost its text", c.name)
		}
		if last := sys[len(sys)-1].(*jsonx.Object).Str("text"); last != workflowNudge {
			t.Errorf("%s: last block is not the nudge", c.name)
		}
	}
}
