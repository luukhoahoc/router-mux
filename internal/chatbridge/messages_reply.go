package chatbridge

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

const pingEvery = 5 * time.Second

// MessagesWriter turns the Chat Completions reply written to it into an Anthropic Messages reply. Text streams as it
// arrives; tool calls go out once complete, so a client never runs a partial one. Call Close when the provider is done.
type MessagesWriter struct {
	http.ResponseWriter
	model   string
	stream  bool
	status  int
	started bool
	buf     []byte
	text    strings.Builder
	calls   []*replyItem
	byIndex map[int]*replyItem
	usage   *jsonx.Object
	finish  string
	failed  bool
	sent    time.Time
}

func NewMessagesWriter(w http.ResponseWriter, model string, stream bool) *MessagesWriter {
	return &MessagesWriter{ResponseWriter: w, model: model, stream: stream, byIndex: map[int]*replyItem{}}
}

func (w *MessagesWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
}

func (w *MessagesWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok && w.started {
		f.Flush()
	}
}

func (w *MessagesWriter) Write(b []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	w.buf = append(w.buf, b...)
	if w.status != http.StatusOK || !w.stream || !w.isSSE() {
		return len(b), nil
	}
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			return len(b), nil
		}
		line := w.buf[:i]
		w.buf = w.buf[i+1:]
		if err := w.line(line); err != nil {
			return 0, err
		}
	}
}

func (w *MessagesWriter) isSSE() bool {
	return strings.Contains(w.Header().Get("Content-Type"), "text/event-stream")
}

func (w *MessagesWriter) line(b []byte) error {
	data, ok := bytes.CutPrefix(bytes.TrimSpace(b), []byte("data:"))
	if !ok || len(bytes.TrimSpace(data)) == 0 || string(bytes.TrimSpace(data)) == "[DONE]" {
		return nil
	}
	j, err := jsonx.ParseObject(data)
	if err != nil {
		w.failed = true
		return nil
	}
	return w.consume(j)
}

func (w *MessagesWriter) consume(j *jsonx.Object) error {
	if j.Val("error") != nil {
		w.failed = true
		return nil
	}
	if u := j.Obj("usage"); u != nil {
		w.usage = u
	}
	for _, v := range j.Arr("choices") {
		c, _ := v.(*jsonx.Object)
		if idx, _ := jsonx.Int(c.Val("index")); idx != 0 {
			continue
		}
		d := c.Obj("delta")
		if d == nil {
			d = c.Obj("message")
		}
		if s := d.Str("content"); s != "" {
			if err := w.addText(s); err != nil {
				return err
			}
		}
		for i, v := range d.Arr("tool_calls") {
			t, _ := v.(*jsonx.Object)
			idx, ok := jsonx.Int(t.Val("index"))
			if !ok {
				idx = i
			}
			call := w.byIndex[idx]
			if call == nil {
				call = &replyItem{}
				w.byIndex[idx] = call
				w.calls = append(w.calls, call)
			}
			if id := t.Str("id"); id != "" {
				call.callID = id
			}
			call.name.WriteString(t.Obj("function").Str("name"))
			call.value.WriteString(t.Obj("function").Str("arguments"))
		}
		if f := c.Str("finish_reason"); f != "" {
			w.finish = f
		}
	}
	if !w.stream {
		return nil
	}
	if err := w.start(); err != nil {
		return err
	}
	if time.Since(w.sent) > pingEvery { // reasoning and tool arguments are silent: keep the client's idle timer alive
		return w.event("ping")
	}
	return nil
}

func (w *MessagesWriter) addText(s string) error {
	first := w.text.Len() == 0
	w.text.WriteString(s)
	if !w.stream {
		return nil
	}
	if err := w.start(); err != nil {
		return err
	}
	if first {
		if err := w.event("content_block_start", "index", 0, "content_block", jsonx.Obj("type", "text", "text", "")); err != nil {
			return err
		}
	}
	return w.event("content_block_delta", "index", 0, "delta", jsonx.Obj("type", "text_delta", "text", s))
}

func (w *MessagesWriter) event(kind string, fields ...any) error {
	ev := jsonx.Obj(append([]any{"type", kind}, fields...)...)
	w.sent = time.Now()
	_, err := fmt.Fprintf(w.ResponseWriter, "event: %s\ndata: %s\n\n", kind, jsonx.MustMarshal(ev))
	w.Flush()
	return err
}

func (w *MessagesWriter) begin(contentType string) {
	w.started = true
	w.Header().Del("Content-Length")
	w.Header().Set("Content-Type", contentType)
	w.ResponseWriter.WriteHeader(w.status)
}

func (w *MessagesWriter) start() error {
	if w.started {
		return nil
	}
	w.begin("text/event-stream")
	return w.event("message_start", "message", w.message([]any{}, nil, messagesUsage(nil)))
}

func (w *MessagesWriter) message(content []any, stop any, usage *jsonx.Object) *jsonx.Object {
	return jsonx.Obj("id", responseID("msg_"), "type", "message", "role", "assistant", "model", w.model, "content", content,
		"stop_reason", stop, "stop_sequence", nil, "usage", usage)
}

// messagesUsage splits prompt_tokens the way Anthropic counts them: input_tokens leaves out cache reads and writes.
func messagesUsage(u *jsonx.Object) *jsonx.Object {
	n := func(o *jsonx.Object, k string) int { i, _ := jsonx.Int(o.Val(k)); return i }
	d := u.Obj("prompt_tokens_details")
	read, written := n(d, "cached_tokens"), n(d, "cache_write_tokens")
	return jsonx.Obj("input_tokens", max(0, n(u, "prompt_tokens")-read-written), "cache_creation_input_tokens", written,
		"cache_read_input_tokens", read, "output_tokens", n(u, "completion_tokens"))
}

// toolUses returns the finished calls as tool_use blocks. A reply cut by the token limit loses its last, partial call.
func (w *MessagesWriter) toolUses() ([]any, error) {
	out := []any{}
	for _, c := range w.calls {
		args := c.value.String()
		if args == "" {
			args = "{}"
		}
		in, err := jsonx.ParseObject([]byte(args))
		if err != nil || c.name.Len() == 0 {
			if w.finish == "length" {
				continue
			}
			return nil, fmt.Errorf("upstream returned an invalid tool call")
		}
		if c.callID == "" {
			c.callID = responseID("toolu_")
		}
		out = append(out, jsonx.Obj("type", "tool_use", "id", c.callID, "name", c.name.String(), "input", in))
	}
	return out, nil
}

// Close finishes the reply. It writes nothing when the provider wrote nothing: the server then reports its error.
func (w *MessagesWriter) Close() error {
	if w.status == 0 {
		return nil
	}
	if w.status != http.StatusOK {
		return w.fail(w.status, upstreamMessage(w.buf))
	}
	if w.stream && w.isSSE() || w.started {
		if err := w.line(w.buf); err != nil {
			return err
		}
	} else if j, err := jsonx.ParseObject(w.buf); err != nil {
		w.failed = true
	} else if err := w.consume(j); err != nil {
		return err
	}
	tools, err := w.toolUses()
	if err != nil || w.failed || w.finish == "" {
		return w.fail(http.StatusBadGateway, "upstream Chat Completions did not return a complete reply")
	}
	stop := "end_turn"
	switch {
	case w.finish == "length":
		stop = "max_tokens"
	case w.finish == "content_filter":
		stop = "refusal"
	case len(tools) > 0:
		stop = "tool_use"
	}
	if !w.stream {
		content := []any{}
		if w.text.Len() > 0 {
			content = append(content, jsonx.Obj("type", "text", "text", w.text.String()))
		}
		w.begin("application/json")
		_, err := w.ResponseWriter.Write(jsonx.MustMarshal(w.message(append(content, tools...), stop, messagesUsage(w.usage))))
		return err
	}
	return w.finishStream(tools, stop)
}

func (w *MessagesWriter) finishStream(tools []any, stop string) error {
	i := 0
	if w.text.Len() > 0 {
		if err := w.event("content_block_stop", "index", 0); err != nil {
			return err
		}
		i = 1
	}
	for _, v := range tools {
		block := v.(*jsonx.Object)
		args := string(jsonx.MustMarshal(block.Val("input")))
		block.Set("input", jsonx.NewObject())
		if err := w.event("content_block_start", "index", i, "content_block", block); err != nil {
			return err
		}
		if err := w.event("content_block_delta", "index", i, "delta", jsonx.Obj("type", "input_json_delta", "partial_json", args)); err != nil {
			return err
		}
		if err := w.event("content_block_stop", "index", i); err != nil {
			return err
		}
		i++
	}
	if err := w.event("message_delta", "delta", jsonx.Obj("stop_reason", stop, "stop_sequence", nil), "usage", messagesUsage(w.usage)); err != nil {
		return err
	}
	return w.event("message_stop")
}

// upstreamMessage is the error text of an OpenAI-shaped error body.
func upstreamMessage(body []byte) string {
	j, _ := jsonx.ParseObject(body)
	if s := j.Obj("error").Str("message"); s != "" {
		return s
	}
	if len(body) > 0 && json.Valid(body) && len(body) < 500 {
		return string(body)
	}
	return "upstream request failed"
}

func (w *MessagesWriter) fail(code int, msg string) error {
	kind := "api_error"
	switch code {
	case 400:
		kind = "invalid_request_error"
	case 401:
		kind = "authentication_error"
	case 403:
		kind = "permission_error"
	case 404:
		kind = "not_found_error"
	case 429:
		kind = "rate_limit_error"
	}
	e := jsonx.Obj("type", kind, "message", msg)
	if w.started {
		return w.event("error", "error", e)
	}
	w.status = code
	w.begin("application/json")
	_, err := w.ResponseWriter.Write(jsonx.MustMarshal(jsonx.Obj("type", "error", "error", e)))
	return err
}
