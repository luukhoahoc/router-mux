package claudemsg

import (
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/chatbridge"
	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

// Regression: Codex 0.173 sends its tools in an additional_tools input item; the Claude bridge only reads top-level tools.
func TestClaudeSeesHoistedCodexTools(t *testing.T) {
	j, err := jsonx.ParseObject([]byte(`{"input":[{"type":"additional_tools","tools":[
		{"type":"namespace","name":"functions","tools":[{"type":"custom","name":"exec"},{"type":"function","name":"wait","parameters":{"type":"object"}}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if out, _, _ := Tools(j.Arr("tools"), false); len(out) != 0 {
		t.Fatalf("precondition: expected no tools before hoist, got %d", len(out))
	}
	chatbridge.HoistAdditionalTools(j)
	out, _, _ := Tools(j.Arr("tools"), false)
	if len(out) != 2 {
		t.Fatalf("claude tools after hoist: %d, want 2", len(out))
	}
}
