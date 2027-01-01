package providers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/chatbridge"
	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
	"github.com/LuuKhoaHoc/router-mux/internal/provider"
)

// A streaming chat request whose upstream fails before writing (no usable login) must return that error with nothing
// sent, so the server can still answer with its status. It used to get an empty 200 event stream.
func TestChatStreamReportsErrorBeforeFirstByte(t *testing.T) {
	fail := func(context.Context, *jsonx.Object, http.ResponseWriter) error {
		return provider.Errorf(401, "token_cmd of provider 'claude' returned nothing")
	}
	j, err := jsonx.ParseObject([]byte(`{"model":"m","stream":true,"messages":[{"role":"user","content":"hi"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for range 50 {
		w := httptest.NewRecorder()
		err = chatbridge.Serve(context.Background(), j, w, pipeOpen(fail), "")
		var pe *provider.Error
		if !errors.As(err, &pe) || pe.Status != 401 {
			t.Fatalf("err = %v; want a 401 provider error", err)
		}
		if ct := w.Header().Get("Content-Type"); ct != "" || w.Body.Len() != 0 {
			t.Fatalf("response started before the error: content-type %q, %d body bytes", ct, w.Body.Len())
		}
	}
}
