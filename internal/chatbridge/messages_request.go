package chatbridge

import (
	"fmt"
	"strings"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

// FromMessages converts an Anthropic Messages request into a Chat Completions request. Earlier thinking blocks and
// Anthropic server tools have no Chat Completions form and are left out; other unknown content is an error.
func FromMessages(j *jsonx.Object) (*jsonx.Object, error) {
	messages := []any{}
	if s := systemText(j.Val("system")); s != "" {
		messages = append(messages, jsonx.Obj("role", "system", "content", s))
	}
	for _, v := range j.Arr("messages") {
		m, _ := v.(*jsonx.Object)
		var err error
		switch role := m.Str("role"); role {
		case "system":
			messages = append(messages, jsonx.Obj("role", "system", "content", text(m.Val("content"))))
		case "assistant":
			messages, err = appendAssistant(messages, m.Val("content"))
		case "user":
			messages, err = appendUser(messages, m.Val("content"))
		default:
			err = fmt.Errorf("unsupported message role %q", role)
		}
		if err != nil {
			return nil, err
		}
	}
	out := jsonx.Obj("model", j.Val("model"), "messages", messages)
	for _, k := range []string{"max_tokens", "temperature", "top_p"} {
		if v := j.Val(k); v != nil {
			out.Set(k, v)
		}
	}
	if stop := j.Arr("stop_sequences"); len(stop) > 0 {
		out.Set("stop", stop)
	}
	if j.Bool("stream") {
		out.Set("stream", true)
		out.Set("stream_options", jsonx.Obj("include_usage", true))
	}
	if cfg := j.Obj("output_config"); cfg != nil {
		if e := cfg.Str("effort"); e != "" && j.Obj("thinking").Str("type") != "disabled" {
			out.Set("reasoning_effort", e)
		}
		if f := cfg.Obj("format"); f.Str("type") == "json_schema" {
			out.Set("response_format", jsonx.Obj("type", "json_schema", "json_schema", jsonx.Obj("name", "output", "schema", f.Val("schema"))))
		}
	}
	setTools(out, j)
	return out, nil
}

// systemText joins the system prompt. Claude Code's billing header changes on every request and would break prompt caching.
func systemText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	a, _ := v.([]any)
	parts := []string{}
	for _, b := range a {
		o, _ := b.(*jsonx.Object)
		if s := o.Str("text"); s != "" && !strings.HasPrefix(s, "x-anthropic-billing-header") {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n\n")
}

func setTools(out, j *jsonx.Object) {
	tools := []any{}
	for _, v := range j.Arr("tools") {
		t, _ := v.(*jsonx.Object)
		if t.Obj("input_schema") == nil { // server tools (web_search_...) run at Anthropic only
			continue
		}
		tools = append(tools, jsonx.Obj("type", "function", "function",
			jsonx.Obj("name", t.Val("name"), "description", t.Str("description"), "parameters", t.Val("input_schema"))))
	}
	if len(tools) == 0 {
		return
	}
	out.Set("tools", tools)
	c := j.Obj("tool_choice")
	switch c.Str("type") {
	case "auto", "none":
		out.Set("tool_choice", c.Str("type"))
	case "any":
		out.Set("tool_choice", "required")
	case "tool":
		out.Set("tool_choice", jsonx.Obj("type", "function", "function", jsonx.Obj("name", c.Val("name"))))
	}
	if c.Bool("disable_parallel_tool_use") {
		out.Set("parallel_tool_calls", false)
	}
}

func appendAssistant(messages []any, content any) ([]any, error) {
	if s, ok := content.(string); ok {
		return append(messages, jsonx.Obj("role", "assistant", "content", s)), nil
	}
	a, _ := content.([]any)
	texts, calls := []any{}, []any{}
	for _, v := range a {
		b, _ := v.(*jsonx.Object)
		switch t := b.Str("type"); t {
		case "text":
			texts = append(texts, b)
		case "tool_use":
			args := "{}"
			if in := b.Obj("input"); in != nil {
				args = string(jsonx.MustMarshal(in))
			}
			calls = append(calls, jsonx.Obj("id", b.Val("id"), "type", "function", "function", jsonx.Obj("name", b.Val("name"), "arguments", args)))
		case "thinking", "redacted_thinking", "server_tool_use", "web_search_tool_result":
		default:
			return nil, fmt.Errorf("unsupported assistant content type %q", t)
		}
	}
	if len(texts) == 0 && len(calls) == 0 {
		return messages, nil
	}
	m := jsonx.Obj("role", "assistant", "content", text(texts))
	if len(calls) > 0 {
		m.Set("tool_calls", calls)
	}
	return append(messages, m), nil
}

// appendUser puts tool results first, as role "tool". That role takes text only, so their images follow in the user message.
func appendUser(messages []any, content any) ([]any, error) {
	if s, ok := content.(string); ok {
		return append(messages, jsonx.Obj("role", "user", "content", s)), nil
	}
	a, _ := content.([]any)
	parts := []any{}
	for _, v := range a {
		b, _ := v.(*jsonx.Object)
		if b.Str("type") != "tool_result" {
			p, err := userPart(b)
			if err != nil {
				return nil, err
			}
			parts = append(parts, p)
			continue
		}
		result := b.Val("content")
		if blocks, ok := result.([]any); ok {
			texts := []string{}
			for _, x := range blocks {
				o, _ := x.(*jsonx.Object)
				switch o.Str("type") {
				case "text":
					texts = append(texts, o.Str("text"))
				case "image":
					p, err := userPart(o)
					if err != nil {
						return nil, err
					}
					parts = append(parts, p)
					texts = append(texts, "[image attached in the next message]")
				default:
					texts = append(texts, string(jsonx.MustMarshal(x)))
				}
			}
			result = strings.Join(texts, "\n")
		}
		s, _ := result.(string)
		if b.Bool("is_error") {
			s = "Error: " + s
		}
		messages = append(messages, jsonx.Obj("role", "tool", "tool_call_id", b.Val("tool_use_id"), "content", s))
	}
	if len(parts) > 0 {
		messages = append(messages, jsonx.Obj("role", "user", "content", parts))
	}
	return messages, nil
}

func userPart(b *jsonx.Object) (any, error) {
	switch t := b.Str("type"); t {
	case "text":
		return jsonx.Obj("type", "text", "text", b.Str("text")), nil
	case "image":
		src := b.Obj("source")
		url := src.Str("url")
		if src.Str("type") == "base64" {
			url = "data:" + src.Str("media_type") + ";base64," + src.Str("data")
		}
		if url != "" {
			return jsonx.Obj("type", "image_url", "image_url", jsonx.Obj("url", url)), nil
		}
		return nil, fmt.Errorf("unsupported image source %q", src.Str("type"))
	default:
		return nil, fmt.Errorf("unsupported user content type %q", t)
	}
}
