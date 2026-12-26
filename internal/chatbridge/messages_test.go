package chatbridge

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

func TestFromMessages(t *testing.T) {
	j := mustParseObject(t, `{"model":"m","max_tokens":9,"stream":true,
		"system":[{"type":"text","text":"x-anthropic-billing-header: cch=1"},{"type":"text","text":"Be brief."}],
		"thinking":{"type":"adaptive"},"output_config":{"effort":"xhigh"},
		"tools":[{"name":"Read","description":"d","input_schema":{"type":"object"}},{"type":"web_search_20250305","name":"web_search"}],
		"tool_choice":{"type":"any","disable_parallel_tool_use":true},
		"messages":[{"role":"user","content":"hi"},
			{"role":"assistant","content":[{"type":"thinking","thinking":"t","signature":"s"},{"type":"text","text":"ok"},{"type":"tool_use","id":"c1","name":"Read","input":{"p":1}}]},
			{"role":"user","content":[{"type":"tool_result","tool_use_id":"c1","is_error":true,"content":[{"type":"text","text":"gone"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"AA"}}]},{"type":"text","text":"next"}]}]}`)
	got, err := FromMessages(j)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"model":"m","messages":[{"role":"system","content":"Be brief."},{"role":"user","content":"hi"},` +
		`{"role":"assistant","content":"ok","tool_calls":[{"id":"c1","type":"function","function":{"name":"Read","arguments":"{\"p\":1}"}}]},` +
		`{"role":"tool","tool_call_id":"c1","content":"Error: gone\n[image attached in the next message]"},` +
		`{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,AA"}},{"type":"text","text":"next"}]}],` +
		`"max_tokens":9,"stream":true,"stream_options":{"include_usage":true},"reasoning_effort":"xhigh",` +
		`"tools":[{"type":"function","function":{"name":"Read","description":"d","parameters":{"type":"object"}}}],"tool_choice":"required","parallel_tool_calls":false}`
	if s := string(jsonx.MustMarshal(got)); s != want {
		t.Fatalf("got  %s\nwant %s", s, want)
	}
	bad := mustParseObject(t, `{"messages":[{"role":"user","content":[{"type":"document"}]}]}`)
	if _, err := FromMessages(bad); err == nil {
		t.Fatal("an unsupported content type must be an error, not dropped silently")
	}
}

func TestMessagesWriter(t *testing.T) {
	const sse, plain = "text/event-stream", "application/json"
	const usage = `"usage":{"prompt_tokens":10,"completion_tokens":3,"prompt_tokens_details":{"cached_tokens":4}}`
	call := func(args string) string {
		return `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"Read","arguments":"` + args + `"}}]}}]}` + "\n\n"
	}
	for _, tc := range []struct {
		name, ctype, body string
		stream            bool
		status, wantCode  int
		want, reject      []string
	}{
		{"streams text then a tool call", sse, `data: {"choices":[{"index":0,"delta":{"content":"hey"}}]}` + "\r\n\r\n" + call(`{\"p\":`) +
			`data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"1}"}}]},"finish_reason":"tool_calls"}],` + usage + "}\n\ndata: [DONE]\n\n",
			true, 200, 200, []string{`"text_delta","text":"hey"`, `"index":1,"content_block":{"type":"tool_use","id":"c1","name":"Read","input":{}}`,
				`"partial_json":"{\"p\":1}"`, `"stop_reason":"tool_use"`, `"input_tokens":6`, `"cache_read_input_tokens":4`, "event: message_stop"}, nil},
		{"plain JSON", plain, `{"choices":[{"index":0,"message":{"content":"hey"},"finish_reason":"stop"}],` + usage + `}`,
			false, 200, 200, []string{`"content":[{"type":"text","text":"hey"}]`, `"stop_reason":"end_turn"`, `"output_tokens":3`}, []string{"event:"}},
		{"JSON reply to a stream request", plain, `{"choices":[{"index":0,"message":{"content":"hey"},"finish_reason":"stop"}]}`,
			true, 200, 200, []string{"event: message_start", `"text":"hey"`, "event: message_stop"}, nil},
		{"cut by the token limit drops the partial call", sse, call(`{\"p\":`) + `data: {"choices":[{"index":0,"delta":{},"finish_reason":"length"}]}` + "\n\n",
			true, 200, 200, []string{`"stop_reason":"max_tokens"`}, []string{"tool_use"}},
		{"a broken stream is an error, not a finished turn", sse, `data: {"choices":[{"index":0,"delta":{"content":"he"}}]}` + "\n\n",
			true, 200, 200, []string{"event: error"}, []string{"message_stop"}},
		{"upstream error keeps its status and text", plain, `{"error":{"message":"quota"}}`,
			true, 429, 429, []string{`{"type":"error","error":{"type":"rate_limit_error","message":"quota"}}`}, []string{"event:"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			w := NewMessagesWriter(rec, "m", tc.stream)
			w.Header().Set("Content-Type", tc.ctype)
			w.WriteHeader(tc.status)
			for i := 0; i < len(tc.body); i += 7 { // chunks that cut lines anywhere
				if _, err := io.WriteString(w, tc.body[i:min(i+7, len(tc.body))]); err != nil {
					t.Fatal(err)
				}
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			out := rec.Body.String()
			if rec.Code != tc.wantCode {
				t.Errorf("status %d, want %d", rec.Code, tc.wantCode)
			}
			for _, s := range tc.want {
				if !strings.Contains(out, s) {
					t.Errorf("missing %s in\n%s", s, out)
				}
			}
			for _, s := range tc.reject {
				if strings.Contains(out, s) {
					t.Errorf("unexpected %s in\n%s", s, out)
				}
			}
		})
	}
	rec := httptest.NewRecorder()
	if err := NewMessagesWriter(rec, "m", true).Close(); err != nil || rec.Body.Len() != 0 {
		t.Error("nothing written upstream: the server must be free to report its own error")
	}
}
