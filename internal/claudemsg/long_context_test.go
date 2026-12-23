package claudemsg

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

// modelOf reads the model field of an upstream request body; it runs in the server goroutine, so it must not Fatal.
func modelOf(b []byte) string {
	o, err := jsonx.ParseObject(b)
	if err != nil {
		return ""
	}
	return o.Str("model")
}

func TestSplit1M(t *testing.T) {
	for _, c := range []struct {
		in, base string
		long     bool
	}{
		{"claude-sonnet-5-5[1m]", "claude-sonnet-5-5", true},
		{"claude-sonnet-5-5", "claude-sonnet-5-5", false},
		{"[1m]", "", true},
	} {
		if base, long := Split1M(c.in); base != c.base || long != c.long {
			t.Errorf("Split1M(%q) = %q, %v; want %q, %v", c.in, base, long, c.base, c.long)
		}
	}
}

// The 1M variant must reach Anthropic as the plain id plus the 1M beta, keeping the client's own betas.
func TestRelayLongContextSendsBetaAndPlainModel(t *testing.T) {
	var gotModel, gotBeta string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBeta = r.Header.Get("anthropic-beta")
		gotModel = modelOf(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message"}`))
	}))
	defer srv.Close()
	u := NewUpstream(srv.URL, func() (map[string]string, error) {
		return map[string]string{"anthropic-beta": "oauth-2025-04-20"}, nil
	}, false)
	j, err := jsonx.ParseObject([]byte(`{"model":"claude-sonnet-5-5[1m]","max_tokens":1,"messages":[{"role":"user","content":"hi"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	if err := u.Relay(context.Background(), j, "/messages", "effort-2025-11-24", rec); err != nil {
		t.Fatal(err)
	}
	if gotModel != "claude-sonnet-5-5" {
		t.Errorf("upstream model = %q, want plain id", gotModel)
	}
	for _, want := range []string{Beta1M, "oauth-2025-04-20", "effort-2025-11-24"} {
		if !strings.Contains(gotBeta, want) {
			t.Errorf("anthropic-beta %q lacks %q", gotBeta, want)
		}
	}
}

func TestStreamLongContextSendsBetaAndPlainModel(t *testing.T) {
	var gotModel, gotBeta string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBeta = r.Header.Get("anthropic-beta")
		gotModel = modelOf(b)
		w.WriteHeader(400) // stop before SSE parsing; the request is what matters here
		_, _ = w.Write([]byte(`{"type":"error"}`))
	}))
	defer srv.Close()
	u := NewUpstream(srv.URL, func() (map[string]string, error) {
		return map[string]string{"x-api-key": "k"}, nil
	}, false)
	j, err := jsonx.ParseObject([]byte(`{"model":"claude-sonnet-5-5[1m]","input":"hi"}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = u.Stream(context.Background(), j, httptest.NewRecorder())
	if gotModel != "claude-sonnet-5-5" {
		t.Errorf("upstream model = %q, want plain id", gotModel)
	}
	if !strings.Contains(gotBeta, Beta1M) {
		t.Errorf("anthropic-beta %q lacks %q", gotBeta, Beta1M)
	}
}
