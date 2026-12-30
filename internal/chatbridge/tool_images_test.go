package chatbridge

import (
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

// A screenshot returned by a tool must reach the model; only text-only results stay a plain string.
func TestToResponsesKeepsToolResultImages(t *testing.T) {
	j := mustParseObject(t, `{"model":"m","messages":[
		{"role":"tool","tool_call_id":"c1","content":[{"type":"text","text":"shot"},{"type":"image_url","image_url":{"url":"data:image/png;base64,AA"}}]},
		{"role":"tool","tool_call_id":"c2","content":[{"type":"text","text":"a"},{"type":"text","text":"b"}]}]}`)

	items := ToResponses(j, "").Arr("input")

	want := []string{
		`[{"type":"input_text","text":"shot"},{"type":"input_image","image_url":"data:image/png;base64,AA"}]`,
		`"a\nb"`,
	}
	if len(items) != len(want) {
		t.Fatalf("got %d items, want %d", len(items), len(want))
	}
	for i, w := range want {
		got := jsonx.MustMarshal(items[i].(*jsonx.Object).Val("output"))
		if string(got) != string(jsonx.MustMarshal(mustParseObject(t, `{"v":`+w+`}`).Val("v"))) {
			t.Errorf("item %d output = %s, want %s", i, got, w)
		}
	}
}
