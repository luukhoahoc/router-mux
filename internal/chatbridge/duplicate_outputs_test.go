package chatbridge

import (
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

// Regression: exec notify() repeats a call_id and Anthropic rejects a second tool_result.
func TestMergeDuplicateOutputs(t *testing.T) {
	j := mustParseObject(t, `{"input":[
		{"type":"custom_tool_call","call_id":"a","name":"exec","input":"x"},
		{"type":"custom_tool_call_output","call_id":"a","output":"note"},
		{"type":"custom_tool_call_output","call_id":"a","output":[{"type":"input_text","text":"done"}]},
		{"type":"function_call","call_id":"b","name":"wait","arguments":"{}"},
		{"type":"custom_tool_call_output","call_id":"a","output":"late"},
		{"type":"function_call_output","call_id":"b","output":"ok"}]}`)
	if n := MergeDuplicateOutputs(j); n != 2 {
		t.Fatalf("handled %d extra outputs, want 2", n)
	}
	want := `[{"type":"custom_tool_call","call_id":"a","name":"exec","input":"x"},` +
		`{"type":"custom_tool_call_output","call_id":"a","output":[{"type":"input_text","text":"note"},{"type":"input_text","text":"done"}]},` +
		`{"type":"function_call","call_id":"b","name":"wait","arguments":"{}"},` +
		`{"type":"function_call_output","call_id":"b","output":"ok"},` +
		`{"type":"custom_tool_call_output","output":"late"}]`
	if got := string(jsonx.MustMarshal(j.Val("input"))); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}
