package chatbridge

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

func parseBridgeObject(t *testing.T, s string) *jsonx.Object {
	t.Helper()
	j, err := jsonx.ParseObject([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func TestCacheUsageRoundTrip(t *testing.T) {
	chat := parseBridgeObject(t, `{"prompt_tokens":15,"completion_tokens":7,"prompt_tokens_details":{"cached_tokens":3,"cache_write_tokens":2}}`)
	got := usage(jsonx.Obj("usage", responsesUsage(chat)))
	details := got.Obj("prompt_tokens_details")
	for key, want := range map[string]int{"cached_tokens": 3, "cache_write_tokens": 2} {
		if n, ok := jsonx.Int(details.Val(key)); !ok || n != want {
			t.Fatalf("%s: got %s", key, jsonx.MustMarshal(got))
		}
	}
}

func TestResponsesToolHistory(t *testing.T) {
	j := parseBridgeObject(t, `{
		"model":"deepseek", "instructions":"system prompt", "stream":true, "max_output_tokens":100,
		"reasoning":{"effort":"low"},
		"tools":[{"type":"namespace","name":"ns","tools":[{"type":"function","name":"lookup"}]},
		         {"type":"custom","name":"patch"},{"type":"function","name":"ns__lookup"}],
		"input":[{"role":"developer","content":[{"type":"input_text","text":"developer prompt"}]},
		         {"type":"reasoning","encrypted_content":"opaque"},
		         {"type":"message","role":"assistant","content":"Checking"},
		         {"type":"function_call","namespace":"ns","name":"lookup","call_id":"a","arguments":"{}"},
		         {"type":"custom_tool_call","name":"patch","call_id":"b","input":"patch text"},
		         {"type":"function_call_output","call_id":"a","output":"A"},
		         {"type":"custom_tool_call_output","call_id":"b","output":"B"},
		         {"type":"function_call_output","output":"Desktop snapshot"}]
	}`)
	chat, tools, err := FromResponses(j)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != 3 || tools["ns__lookup"].namespace != "ns" || !tools["patch"].custom {
		t.Fatalf("wrong tool mapping: %#v", tools)
	}
	messages := chat.Arr("messages")
	if len(messages) != 6 || !chat.Bool("stream") || chat.Str("reasoning_effort") != "low" {
		t.Fatal(string(jsonx.MustMarshal(chat)))
	}
	assistant := messages[2].(*jsonx.Object)
	calls := assistant.Arr("tool_calls")
	if len(calls) != 2 || assistant.Str("content") != "Checking" {
		t.Fatal(string(jsonx.MustMarshal(assistant)))
	}
	if args := calls[1].(*jsonx.Object).Obj("function").Str("arguments"); args != `{"input":"patch text"}` {
		t.Fatal(args)
	}
	if tail := messages[5].(*jsonx.Object); tail.Str("role") != "user" || tail.Str("content") != "[tool output]\nDesktop snapshot" {
		t.Fatal(string(jsonx.MustMarshal(tail)))
	}
	if _, _, err := FromResponses(parseBridgeObject(t, `{"previous_response_id":"resp_storage"}`)); err == nil {
		t.Fatal("accepted non-inline history")
	}
}

func TestChatSSEAsResponses(t *testing.T) {
	const sse = `data: {"choices":[{"delta":{"content":"Check"}}]}

data: {"choices":[{"delta":{"content":"ing","tool_calls":[{"index":1,"id":"b","function":{"name":"patch","arguments":"{\"input\":"}},{"index":0,"id":"a","function":{"name":"ns__lookup","arguments":"{"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"}"}},{"index":1,"function":{"arguments":"\"diff\"}"}}]},"finish_reason":"tool_calls"}]}

data: {"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":5}}

data: [DONE]

`
	tools := responseTools{"ns__lookup": {namespace: "ns", name: "lookup"}, "patch": {name: "patch", custom: true}}
	w := httptest.NewRecorder()
	if err := ReplyAsResponses(w, strings.NewReader(sse), "rc/deepseek", true, tools); err != nil {
		t.Fatal(err)
	}
	var events []*jsonx.Object
	for line := range strings.SplitSeq(w.Body.String(), "\n") {
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			events = append(events, parseBridgeObject(t, data))
		}
	}
	last := events[len(events)-1]
	if events[0].Str("type") != "response.created" || last.Str("type") != "response.completed" {
		t.Fatal(w.Body.String())
	}
	for i, e := range events {
		if seq, ok := jsonx.Int(e.Val("sequence_number")); !ok || seq != i {
			t.Fatalf("bad event sequence at %d", i)
		}
	}
	r := last.Obj("response")
	out := r.Arr("output")
	if len(out) != 3 || out[0].(*jsonx.Object).Arr("content")[0].(*jsonx.Object).Str("text") != "Checking" {
		t.Fatal(w.Body.String())
	}
	f, c := out[1].(*jsonx.Object), out[2].(*jsonx.Object)
	if f.Str("namespace") != "ns" || f.Str("name") != "lookup" || f.Str("call_id") != "a" || f.Str("arguments") != "{}" ||
		c.Str("type") != "custom_tool_call" || c.Str("call_id") != "b" || c.Str("input") != "diff" {
		t.Fatal(w.Body.String())
	}
	if n, _ := jsonx.Int(r.Obj("usage").Val("total_tokens")); n != 17 {
		t.Fatal(w.Body.String())
	}
}

func TestIncompleteChatDoesNotPublishTool(t *testing.T) {
	for _, tc := range []struct{ finish, event string }{
		{`"length"`, "incomplete"}, {`null`, "failed"}, {`"tool_calls"`, "failed"},
	} {
		t.Run(tc.event+tc.finish, func(t *testing.T) {
			w := httptest.NewRecorder()
			body := `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"tool","arguments":"{"}}]},"finish_reason":` + tc.finish + `}]}`
			if err := ReplyAsResponses(w, strings.NewReader(body), "rc/deepseek", true, responseTools{"tool": {name: "tool"}}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(w.Body.String(), "event: response."+tc.event) || strings.Contains(w.Body.String(), "response.output_item.done") {
				t.Fatal(w.Body.String())
			}
		})
	}
}
