package providers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/config"
	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
	"github.com/LuuKhoaHoc/router-mux/internal/provider"
)

func TestResponsesViaChat(t *testing.T) {
	for _, tc := range []struct {
		name, path, request, upstream, want string
		bridge, stream                      bool
		status                              int
	}{
		{"JSON", "/chat/completions", `{"model":"test","input":"ping"}`, `{"choices":[{"message":{"content":"PONG"},"finish_reason":"stop"}],"usage":{"prompt_tokens":4,"completion_tokens":2}}`, `"total_tokens":6`, true, false, 200},
		{"passthrough", "/responses", `{"model":"test","input":"ping"}`, `{"native":true}`, `{"native":true}`, false, false, 200},
		{"chat unchanged", "/chat/completions", `{"model":"test","messages":[{"role":"user","content":"ping"}]}`, `{"native":true}`, `{"native":true}`, true, false, 200},
		{"upstream quota error", "/chat/completions", `{"model":"test","input":"ping","stream":true}`, `{"error":{"code":"insufficient_quota"}}`, `"insufficient_quota"`, true, true, 402},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.path || r.Method != http.MethodPost {
					t.Errorf("unexpected upstream request: %s %s", r.Method, r.URL.Path)
				}
				b, _ := io.ReadAll(r.Body)
				if tc.path == "/chat/completions" && !strings.Contains(string(b), `"messages":[{"role":"user","content":"ping"}]`) {
					t.Errorf("missing messages: %s", b)
				}
				if tc.path == "/responses" && string(b) != tc.request {
					t.Errorf("native request modified: %s", b)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.upstream)
			}))
			defer s.Close()
			p := NewOpenAI("demo", config.Table{"base_url": s.URL, "responses_via_chat": tc.bridge})
			j, err := jsonx.ParseObject([]byte(tc.request))
			if err != nil {
				t.Fatal(err)
			}
			endpoint, subpath := "responses", "/responses"
			if tc.name == "chat unchanged" {
				endpoint, subpath = "chat", tc.path
			}
			w := httptest.NewRecorder()
			if err := p.Serve(t.Context(), &provider.Ctx{Method: http.MethodPost, Endpoint: endpoint, Subpath: subpath, J: j, Model: "test"}, w); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) {
				t.Fatalf("unexpected response: %d %s", w.Code, w.Body)
			}
		})
	}
}
