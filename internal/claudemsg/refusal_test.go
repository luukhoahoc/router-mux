package claudemsg_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/chatbridge"
	"github.com/LuuKhoaHoc/router-mux/internal/claudemsg"
	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

// A safety refusal is an HTTP 200 with no content; clients must see why, and must not take it for
// an empty success or for an error worth retrying.
func TestRefusalIsVisibleAndFinal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(`data: {"type":"message_start","message":{"usage":{"input_tokens":5}}}

data: {"type":"message_delta","delta":{"stop_reason":"refusal","stop_details":{"type":"refusal","category":"cyber","explanation":"Flagged."}},"usage":{"output_tokens":0}}

data: {"type":"message_stop"}

`))
	}))
	defer srv.Close()
	u := claudemsg.NewUpstream(srv.URL, func() (map[string]string, error) { return map[string]string{}, nil }, false)
	rec := httptest.NewRecorder()
	if err := u.Stream(context.Background(), jsonx.Obj("model", "claude-sonnet-5-6", "input", "hi"), rec); err != nil {
		t.Fatal(err)
	}
	const want = "Claude refused this request (cyber): Flagged."
	if s := rec.Body.String(); !strings.Contains(s, "response.failed") || !strings.Contains(s, want) || strings.Contains(s, "response.completed") {
		t.Errorf("responses stream: %s", s)
	}
	final, err := chatbridge.Final(rec.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if s := string(jsonx.MustMarshal(chatbridge.ToChat(final, "m"))); !strings.Contains(s, want) || !strings.Contains(s, `"finish_reason":"content_filter"`) {
		t.Errorf("non-stream chat: %s", s)
	}
	var out strings.Builder
	if _, err := chatbridge.NewChatSSE(&out, "m").Write(rec.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	if s := out.String(); !strings.Contains(s, want) || !strings.Contains(s, `"finish_reason": "content_filter"`) || strings.Contains(s, `"error"`) {
		t.Errorf("chat stream: %s", s)
	}
}
