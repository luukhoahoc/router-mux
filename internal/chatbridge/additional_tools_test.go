package chatbridge

import (
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

// codexAdditional is the shape Codex 0.173 sends: no top-level tools, everything inside an additional_tools item.
const codexAdditional = `{"model":"m","input":[
	{"type":"additional_tools","role":"developer","tools":[
		{"type":"namespace","name":"functions","tools":[{"type":"custom","name":"exec"},{"type":"function","name":"wait"}]},
		{"type":"namespace","name":"clock","tools":[{"type":"function","name":"sleep"}]}]},
	{"role":"user","content":[{"type":"input_text","text":"hi"}]}]}`

func TestHoistAdditionalTools(t *testing.T) {
	j := mustParseObject(t, codexAdditional)
	if n := HoistAdditionalTools(j); n != 2 {
		t.Fatalf("hoisted %d, want 2", n)
	}
	tools := j.Arr("tools")
	if len(tools) != 2 || tools[0].(*jsonx.Object).Str("name") != "functions" {
		t.Fatalf("tools not hoisted in order: %s", jsonx.MustMarshal(j.Val("tools")))
	}
	in := j.Arr("input")
	if len(in) != 1 || in[0].(*jsonx.Object).Str("role") != "user" {
		t.Fatalf("additional_tools item left in input: %s", jsonx.MustMarshal(j.Val("input")))
	}
}

func TestHoistAdditionalToolsKeepsExistingAndDedupes(t *testing.T) {
	j := mustParseObject(t, `{"tools":[{"type":"namespace","name":"clock","tools":[{"type":"function","name":"mine"}]}],
		"input":[{"type":"additional_tools","tools":[
			{"type":"namespace","name":"clock","tools":[{"type":"function","name":"sleep"}]},
			{"type":"namespace","name":"functions","tools":[]}]}]}`)
	if n := HoistAdditionalTools(j); n != 1 {
		t.Fatalf("hoisted %d, want 1", n)
	}
	tools := j.Arr("tools")
	if len(tools) != 2 || tools[0].(*jsonx.Object).Arr("tools")[0].(*jsonx.Object).Str("name") != "mine" {
		t.Fatalf("existing top-level tool was replaced: %s", jsonx.MustMarshal(j.Val("tools")))
	}
}

func TestHoistAdditionalToolsNoItemIsNoop(t *testing.T) {
	const src = `{"tools":[{"type":"function","name":"a"}],"input":[{"role":"user","content":"x"}]}`
	j := mustParseObject(t, src)
	if n := HoistAdditionalTools(j); n != 0 {
		t.Fatalf("hoisted %d, want 0", n)
	}
	if got := string(jsonx.MustMarshal(j)); got != src {
		t.Fatalf("request changed: %s", got)
	}
}

// The Chat Completions bridge only reads top-level tools: after the hoist it must see exec.
func TestHoistedToolsReachChatBridge(t *testing.T) {
	j := mustParseObject(t, codexAdditional)
	HoistAdditionalTools(j)
	chat, tools, err := FromResponses(j)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) == 0 || !tools["functions__exec"].custom {
		t.Fatalf("exec not mapped: %#v", tools)
	}
	if n := len(chat.Arr("tools")); n != 3 {
		t.Fatalf("chat request carries %d tools, want 3", n)
	}
}

func mustParseObject(t *testing.T, s string) *jsonx.Object {
	t.Helper()
	j, err := jsonx.ParseObject([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return j
}
