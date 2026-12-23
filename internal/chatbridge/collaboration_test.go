package chatbridge

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

func TestAliasCollaboration(t *testing.T) {
	const in = `{"tools":[{"type":"namespace","name":"collaboration","tools":[{"type":"function","name":"spawn_agent","parameters":{"type":"object","properties":{"message":{"type":"string","encrypted":true}}}},{"type":"function","name":"list_agents"}]},{"type":"namespace","name":"mcp__slack","tools":[{"type":"function","name":"send_message","parameters":{"properties":{"message":{"encrypted":true}}}}]}],"input":[{"type":"function_call","namespace":"collaboration","name":"spawn_agent"}]}`
	j, err := jsonx.ParseObject([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if !AliasCollaboration(j) {
		t.Fatal("not aliased")
	}
	got := string(jsonx.MustMarshal(j))
	if strings.Contains(got, `"collaboration"`) || strings.Count(got, `"mux_agents"`) != 2 {
		t.Errorf("namespace: %s", got)
	}
	if strings.Count(got, `"encrypted"`) != 1 { // the MCP tool keeps its own marker
		t.Errorf("marker: %s", got)
	}
	plain, _ := jsonx.ParseObject([]byte(`{"tools":[{"type":"function","name":"x"}],"input":"hi"}`))
	if AliasCollaboration(plain) {
		t.Error("aliased a request without collaboration")
	}
}

func TestCollaborationWriter(t *testing.T) {
	const call = `{"type":"function_call","namespace":"mux_agents","name":"spawn_agent","arguments":"{}"}`
	const want = `{"type":"function_call","namespace":"collaboration","name":"spawn_agent","arguments":"{}","encrypted_function_args":[]}`
	sse := "event: response.output_item.done\ndata: {\"item\":" + call + "}\n\ndata: {\"delta\":\"mux_agents\"}\n\ndata: [DONE]"
	for _, c := range []struct{ contentType, in, want string }{
		{"text/event-stream", sse, strings.Replace(sse, call, want, 1)},
		{"application/json", "{\n  \"output\": [\n    " + call + "\n  ]\n}\n", "{\"output\":[" + want + "]}\n"},
	} {
		rec := httptest.NewRecorder()
		rec.Header().Set("Content-Type", c.contentType)
		w := &CollaborationWriter{ResponseWriter: rec}
		for i := 0; i < len(c.in); i += 7 { // the alias straddles chunk boundaries
			if _, err := w.Write([]byte(c.in[i:min(i+7, len(c.in))])); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if got := rec.Body.String(); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.contentType, got, c.want)
		}
	}
}
