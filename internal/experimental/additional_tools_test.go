package experimental

import (
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/chatbridge"
	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

// Regression: Codex 0.173 sends its tools in an additional_tools input item; Zed only reads top-level tools.
func TestZedSeesHoistedCodexTools(t *testing.T) {
	j, err := jsonx.ParseObject([]byte(`{"input":[{"type":"additional_tools","tools":[
		{"type":"namespace","name":"functions","tools":[{"type":"custom","name":"exec"},{"type":"function","name":"wait"}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	z := NewZed(nil, nil)
	if out, _ := z.tools(j.Arr("tools")); len(out) != 0 {
		t.Fatalf("precondition: expected no tools before hoist, got %d", len(out))
	}
	chatbridge.HoistAdditionalTools(j)
	out, amap := z.tools(j.Arr("tools"))
	if len(out) != 2 || amap["functions__exec"] != (nsName{"functions", "exec"}) {
		t.Fatalf("zed tools after hoist: %d, amap=%v", len(out), amap)
	}
}
