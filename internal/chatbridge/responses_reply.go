package chatbridge

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

func responseID(prefix string) string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return prefix + hex.EncodeToString(b[:])
}

type replyItem struct {
	id, callID string
	name       strings.Builder
	value      strings.Builder
}

type responseReply struct {
	tools    responseTools
	response *jsonx.Object
	emit     func(*jsonx.Object) error
	items    []*replyItem
	message  *replyItem
	calls    map[int]*replyItem
	usage    *jsonx.Object
	finish   string
}

func (r *responseReply) event(kind string, fields ...any) error {
	if r.emit == nil {
		return nil
	}
	ev := jsonx.Obj("type", kind)
	for i := 0; i < len(fields); i += 2 {
		ev.Set(fields[i].(string), fields[i+1])
	}
	return r.emit(ev)
}

func (r *responseReply) consume(chunk *jsonx.Object) error {
	if chunk.Obj("error") != nil {
		return fmt.Errorf("upstream chat error")
	}
	if u := chunk.Obj("usage"); u != nil {
		r.usage = u
	}
	for _, v := range chunk.Arr("choices") {
		c, _ := v.(*jsonx.Object)
		if idx, _ := jsonx.Int(c.Val("index")); idx != 0 {
			continue
		}
		d := c.Obj("delta")
		if d == nil {
			d = c.Obj("message")
		}
		if s := d.Str("content"); s != "" {
			if r.message == nil {
				r.message = &replyItem{id: responseID("msg_")}
				r.items = append(r.items, r.message)
				idx := len(r.items) - 1
				msg := jsonx.Obj("type", "message", "id", r.message.id, "role", "assistant", "status", "in_progress", "content", []any{})
				if err := r.event("response.output_item.added", "output_index", idx, "item", msg); err != nil {
					return err
				}
				if err := r.event("response.content_part.added", "output_index", idx, "item_id", r.message.id, "content_index", 0, "part", outputText("")); err != nil {
					return err
				}
			}
			r.message.value.WriteString(s)
			if err := r.event("response.output_text.delta", "output_index", 0, "item_id", r.message.id, "content_index", 0, "delta", s); err != nil {
				return err
			}
		}
		for i, v := range d.Arr("tool_calls") {
			t, _ := v.(*jsonx.Object)
			idx, ok := jsonx.Int(t.Val("index"))
			if !ok {
				idx = i
			}
			item := r.calls[idx]
			if item == nil {
				item = &replyItem{id: responseID("fc_")}
				r.calls[idx] = item
			}
			if id := t.Str("id"); id != "" {
				item.callID = id
			}
			item.name.WriteString(t.Obj("function").Str("name"))
			item.value.WriteString(t.Obj("function").Str("arguments"))
		}
		if finish := c.Str("finish_reason"); finish != "" {
			r.finish = finish
		}
	}
	return nil
}

func outputText(s string) *jsonx.Object {
	return jsonx.Obj("type", "output_text", "text", s, "annotations", []any{})
}

func (r *responseReply) output(incomplete bool) ([]any, error) {
	if !incomplete {
		for i := range len(r.calls) {
			call := r.calls[i]
			if call == nil || call.callID == "" || call.name.Len() == 0 {
				return nil, fmt.Errorf("incomplete upstream tool call")
			}
			r.items = append(r.items, call)
		}
	}
	out := []any{}
	for i, item := range r.items {
		s := item.value.String()
		var o *jsonx.Object
		if item == r.message {
			status := "completed"
			if incomplete {
				status = "incomplete"
			}
			part := outputText(s)
			o = jsonx.Obj("type", "message", "id", item.id, "role", "assistant", "status", status, "content", []any{part})
			if err := r.event("response.output_text.done", "output_index", i, "item_id", item.id, "content_index", 0, "text", s); err != nil {
				return nil, err
			}
			if err := r.event("response.content_part.done", "output_index", i, "item_id", item.id, "content_index", 0, "part", part); err != nil {
				return nil, err
			}
		} else {
			name := item.name.String()
			tool, ok := r.tools[name]
			if !ok {
				return nil, fmt.Errorf("upstream returned an undeclared tool")
			}
			if s == "" {
				s = "{}"
			}
			o = jsonx.Obj("id", item.id, "type", "function_call", "call_id", item.callID, "name", tool.name, "arguments", s, "status", "completed")
			if tool.namespace != "" {
				o.Set("namespace", tool.namespace)
			}
			if tool.custom {
				a, err := jsonx.ParseObject([]byte(s))
				in, ok := a.Val("input").(string)
				if err != nil || !ok {
					return nil, fmt.Errorf("upstream custom tool did not return a string input")
				}
				o.Set("type", "custom_tool_call")
				o.Delete("arguments")
				o.Set("input", in)
			}
			if !tool.custom {
				if _, err := jsonx.ParseObject([]byte(s)); err != nil {
					return nil, fmt.Errorf("upstream tool arguments are not a JSON object")
				}
			}
		}
		out = append(out, o)
	}
	return out, nil
}

func responsesUsage(u *jsonx.Object) *jsonx.Object {
	n := func(o *jsonx.Object, k string) int { i, _ := jsonx.Int(o.Val(k)); return i }
	in, out := n(u, "prompt_tokens"), n(u, "completion_tokens")
	prompt := u.Obj("prompt_tokens_details")
	details := jsonx.Obj("cached_tokens", n(prompt, "cached_tokens"))
	if written, ok := jsonx.Int(prompt.Val("cache_write_tokens")); ok {
		details.Set("cache_write_tokens", written)
	}
	return jsonx.Obj("input_tokens", in, "output_tokens", out, "total_tokens", in+out,
		"input_tokens_details", details,
		"output_tokens_details", jsonx.Obj("reasoning_tokens", n(u.Obj("completion_tokens_details"), "reasoning_tokens")))
}

func (r *responseReply) read(body io.Reader, stream bool) error {
	if !stream {
		const maxReply = 32 << 20
		b, err := io.ReadAll(io.LimitReader(body, maxReply+1))
		if err != nil || len(b) > maxReply {
			return fmt.Errorf("cannot read upstream chat response")
		}
		j, err := jsonx.ParseObject(b)
		if err != nil {
			return fmt.Errorf("invalid upstream chat response")
		}
		return r.consume(j)
	}
	s := bufio.NewScanner(body)
	s.Buffer(make([]byte, 64<<10), 8<<20)
	for s.Scan() {
		data, ok := strings.CutPrefix(s.Text(), "data:")
		if !ok {
			continue
		}
		if strings.TrimSpace(data) == "[DONE]" {
			return nil
		}
		j, err := jsonx.ParseObject([]byte(data))
		if err != nil {
			return fmt.Errorf("invalid upstream chat event")
		}
		if err := r.consume(j); err != nil {
			return err
		}
	}
	return s.Err()
}

// ReplyAsResponses translates a successful Chat Completions response into a Responses JSON body or SSE stream.
func ReplyAsResponses(w http.ResponseWriter, body io.Reader, model string, stream bool, tools responseTools) error {
	r := responseReply{tools: tools, calls: map[int]*replyItem{}, response: jsonx.Obj("id", responseID("resp_"), "object", "response", "model", model,
		"created_at", time.Now().Unix(), "status", "in_progress", "output", []any{}, "error", nil, "incomplete_details", nil)}
	if stream {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		seq := 0
		r.emit = func(ev *jsonx.Object) error {
			ev.Set("sequence_number", seq)
			seq++
			_, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Str("type"), jsonx.MustMarshal(ev))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			return err
		}
		if err := r.event("response.created", "response", r.response); err != nil {
			return err
		}
	}
	fail := func(err error) error {
		if !stream {
			return err
		}
		r.response.Set("status", "failed")
		r.response.Set("error", jsonx.Obj("code", "server_error", "message", "Upstream Chat Completions did not return a valid response"))
		return r.event("response.failed", "response", r.response)
	}
	if err := r.read(body, stream); err != nil {
		return fail(err)
	}
	status := "completed"
	switch r.finish {
	case "stop", "tool_calls":
		if r.message == nil && len(r.calls) == 0 {
			return fail(fmt.Errorf("empty upstream chat response"))
		}
	case "length", "content_filter":
		status = "incomplete"
		reason := r.finish
		if reason == "length" {
			reason = "max_output_tokens"
		}
		r.response.Set("incomplete_details", jsonx.Obj("reason", reason))
	default:
		return fail(fmt.Errorf("missing or unsupported upstream finish reason"))
	}
	out, err := r.output(status != "completed")
	if err != nil {
		return fail(err)
	}
	r.response.Set("status", status)
	r.response.Set("output", out)
	if r.usage != nil {
		r.response.Set("usage", responsesUsage(r.usage))
	}
	if stream {
		for i, item := range out {
			o := item.(*jsonx.Object)
			if o.Str("type") != "message" {
				// Publish calls only after all arguments are validated; never expose a partial call.
				start := o.Clone()
				start.Set("status", "in_progress")
				if o.Str("type") == "custom_tool_call" {
					start.Set("input", "")
				} else {
					start.Set("arguments", "")
				}
				if err := r.event("response.output_item.added", "output_index", i, "item", start); err != nil {
					return err
				}
			}
			if err := r.event("response.output_item.done", "output_index", i, "item", item); err != nil {
				return err
			}
		}
		return r.event("response."+status, "response", r.response)
	}
	w.Header().Set("Content-Type", "application/json")
	_, err = w.Write(jsonx.MustMarshal(r.response))
	return err
}
