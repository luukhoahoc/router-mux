package chatbridge

import (
	"fmt"
	"regexp"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

type responseTool struct {
	namespace, name string
	custom          bool
}

type responseTools map[string]responseTool

var chatToolName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func (t responseTools) wire(namespace, name string) string {
	candidate := name
	if namespace != "" {
		candidate = namespace + "__" + name
	}
	if _, used := t[candidate]; chatToolName.MatchString(candidate) && !used {
		return candidate
	}
	for i := len(t); ; i++ {
		candidate = fmt.Sprintf("mux_tool_%d", i)
		if _, used := t[candidate]; !used {
			return candidate
		}
	}
}

func chatContent(v any, images bool) (any, error) {
	switch c := v.(type) {
	case string:
		return c, nil
	case []any:
		var plain string
		blocks := make([]any, 0, len(c))
		hasImage := false
		for _, block := range c {
			p, _ := block.(*jsonx.Object)
			switch p.Str("type") {
			case "input_text", "output_text", "text":
				s := p.Str("text")
				plain += s
				blocks = append(blocks, jsonx.Obj("type", "text", "text", s))
			case "input_image":
				if !images || p.Str("image_url") == "" {
					return nil, fmt.Errorf("this input image cannot be bridged")
				}
				u := jsonx.Obj("url", p.Str("image_url"))
				if d := p.Str("detail"); d != "" {
					u.Set("detail", d)
				}
				hasImage = true
				blocks = append(blocks, jsonx.Obj("type", "image_url", "image_url", u))
			default:
				return nil, fmt.Errorf("unsupported Responses content part %q", p.Str("type"))
			}
		}
		if hasImage {
			return blocks, nil
		}
		return plain, nil
	case nil:
		return "", nil
	default:
		return nil, fmt.Errorf("expected text or an array of content parts")
	}
}

// FromResponses converts a stateless Responses turn to Chat Completions. The tool map
// restores Codex namespaces and custom-tool types on the way back.
func FromResponses(j *jsonx.Object) (*jsonx.Object, responseTools, error) {
	if j.Str("previous_response_id") != "" || j.Val("conversation") != nil || j.Bool("background") {
		return nil, nil, fmt.Errorf("responses_via_chat requires inline history and a foreground request")
	}
	out := jsonx.Obj("model", j.Str("model"), "stream", j.Bool("stream"))
	for _, k := range []string{"temperature", "top_p", "parallel_tool_calls", "service_tier", "prompt_cache_key"} {
		if v := j.Val(k); v != nil {
			out.Set(k, v)
		}
	}
	if v := j.Val("max_output_tokens"); v != nil {
		out.Set("max_tokens", v)
	}
	if effort := j.Obj("reasoning").Str("effort"); effort != "" {
		out.Set("reasoning_effort", effort)
	}
	if f := j.Obj("text").Obj("format"); f != nil && f.Str("type") != "text" {
		format := jsonx.Obj("type", f.Str("type"))
		if f.Str("type") == "json_schema" {
			schema := f.Clone()
			schema.Delete("type")
			format.Set("json_schema", schema)
		}
		out.Set("response_format", format)
	}

	back := responseTools{}
	wired := map[responseTool]string{}
	var tools []any
	register := func(t *jsonx.Object, ns string) {
		kind, name := t.Str("type"), t.Str("name")
		if (kind != "function" && kind != "custom") || name == "" {
			return // Server-hosted Responses tools have no Chat equivalent.
		}
		key := responseTool{ns, name, kind == "custom"}
		if _, exists := wired[key]; exists {
			return
		}
		wire := back.wire(ns, name)
		wired[key], back[wire] = wire, key
		f := jsonx.Obj("name", wire, "description", t.Str("description"))
		if key.custom {
			f.Set("parameters", jsonx.Obj("type", "object", "properties", jsonx.Obj("input", jsonx.Obj("type", "string")), "required", []any{"input"}, "additionalProperties", false))
		} else {
			for _, k := range []string{"parameters", "strict"} {
				if v := t.Val(k); v != nil {
					f.Set(k, v)
				}
			}
		}
		tools = append(tools, jsonx.Obj("type", "function", "function", f))
	}
	for _, v := range j.Arr("tools") {
		t, _ := v.(*jsonx.Object)
		if t.Str("type") == "namespace" {
			for _, member := range t.Arr("tools") {
				m, _ := member.(*jsonx.Object)
				register(m, t.Str("name"))
			}
		} else {
			register(t, t.Str("namespace"))
		}
	}
	if len(tools) > 0 {
		out.Set("tools", tools)
	} else {
		out.Delete("parallel_tool_calls")
	}
	switch choice := j.Val("tool_choice").(type) {
	case string:
		if len(tools) > 0 {
			out.Set("tool_choice", choice)
		} else if choice == "required" {
			return nil, nil, fmt.Errorf("no bridgeable tools available for required tool_choice")
		}
	case *jsonx.Object:
		wire, ok := wired[responseTool{choice.Str("namespace"), choice.Str("name"), choice.Str("type") == "custom"}]
		if !ok {
			return nil, nil, fmt.Errorf("unsupported Responses tool_choice")
		}
		out.Set("tool_choice", jsonx.Obj("type", "function", "function", jsonx.Obj("name", wire)))
	}

	messages := []any{}
	push := func(role string, c any) {
		messages = append(messages, jsonx.Obj("role", role, "content", c))
	}
	if ins := j.Str("instructions"); ins != "" {
		push("system", ins)
	}
	var items []any
	switch input := j.Val("input").(type) {
	case string:
		items = []any{jsonx.Obj("role", "user", "content", input)}
	case []any:
		items = input
	default:
		return nil, nil, fmt.Errorf("Responses input must be text or an array of items")
	}
	var known = map[string]bool{}
	for _, v := range items {
		it, ok := v.(*jsonx.Object)
		if !ok {
			return nil, nil, fmt.Errorf("Responses input item must be an object")
		}
		switch typ := it.Str("type"); typ {
		case "", "message":
			role := it.Str("role")
			if role == "developer" {
				role = "system"
			}
			if role != "system" && role != "user" && role != "assistant" {
				return nil, nil, fmt.Errorf("unsupported Responses message role %q", role)
			}
			c, err := chatContent(it.Val("content"), role == "user")
			if err != nil {
				return nil, nil, err
			}
			push(role, c)
		case "reasoning":
			// Foreign encrypted reasoning is opaque and must not be forwarded.
		case "function_call", "custom_tool_call":
			key := responseTool{it.Str("namespace"), it.Str("name"), typ == "custom_tool_call"}
			id, args := it.Str("call_id"), it.Str("arguments")
			if id == "" || key.name == "" || known[id] {
				return nil, nil, fmt.Errorf("invalid or duplicate Responses tool call")
			}
			wire := wired[key]
			if wire == "" {
				wire = back.wire(key.namespace, key.name)
				wired[key], back[wire] = wire, key
			}
			if key.custom {
				args = string(jsonx.MustMarshal(jsonx.Obj("input", it.Str("input"))))
			} else if args == "" {
				args = "{}"
			}
			known[id] = true
			var assistant *jsonx.Object
			if len(messages) > 0 {
				assistant, _ = messages[len(messages)-1].(*jsonx.Object)
			}
			if assistant.Str("role") != "assistant" {
				push("assistant", nil)
				assistant = messages[len(messages)-1].(*jsonx.Object)
			}
			assistant.Set("tool_calls", append(assistant.Arr("tool_calls"), jsonx.Obj("id", id, "type", "function", "function", jsonx.Obj("name", wire, "arguments", args))))
		case "function_call_output", "custom_tool_call_output":
			id := it.Str("call_id")
			c, err := chatContent(it.Val("output"), true)
			if err != nil {
				return nil, nil, err
			}
			if !known[id] { // Desktop can inject tool output without a corresponding call.
				label := "[tool output]\n"
				if s, ok := c.(string); ok {
					c = label + s
				} else if blocks, ok := c.([]any); ok {
					c = append([]any{jsonx.Obj("type", "text", "text", label)}, blocks...)
				}
				push("user", c)
			} else {
				messages = append(messages, jsonx.Obj("role", "tool", "tool_call_id", id, "content", c))
			}
		default:
			return nil, nil, fmt.Errorf("unsupported Responses input item %q", typ)
		}
	}
	out.Set("messages", messages)
	return out, back, nil
}
