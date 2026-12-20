package providers

import (
	"context"
	"mime"
	"net/http"
	"time"

	"github.com/LuuKhoaHoc/router-mux/internal/chatbridge"
	"github.com/LuuKhoaHoc/router-mux/internal/httpx"
	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
	"github.com/LuuKhoaHoc/router-mux/internal/provider"
)

func (p *OpenAI) serveResponsesViaChat(ctx context.Context, c *provider.Ctx, w http.ResponseWriter) error {
	j, tools, err := chatbridge.FromResponses(c.J)
	if err != nil {
		return provider.Errorf(http.StatusBadRequest, err.Error())
	}
	stream := j.Bool("stream")
	h := p.headers(c)
	delete(h, "content-type")
	delete(h, "accept")
	h["Content-Type"] = "application/json"
	h["Accept"] = "application/json"
	if stream {
		h["Accept"] = "text/event-stream"
		j.Set("stream_options", jsonx.Obj("include_usage", true))
	}
	timeout := time.Duration(p.Cfg().Int("timeout", 600)) * time.Second
	resp, cancel, err := httpx.Do(ctx, nil, http.MethodPost, p.base()+"/chat/completions", jsonx.MustMarshal(j), h, timeout)
	if err != nil {
		return err
	}
	defer cancel()
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		if ct := resp.Header.Get("Content-Type"); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.WriteHeader(resp.StatusCode)
		return httpx.Relay(w, resp.Body)
	}
	media, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if stream && media != "text/event-stream" {
		return provider.Errorf(http.StatusBadGateway, "upstream Chat Completions did not return SSE")
	}
	return chatbridge.ReplyAsResponses(w, resp.Body, p.Name()+"/"+c.Model, stream, tools)
}
