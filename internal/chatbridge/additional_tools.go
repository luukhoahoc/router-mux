package chatbridge

import "github.com/LuuKhoaHoc/router-mux/internal/jsonx"

// HoistAdditionalTools moves the tools of every `additional_tools` input item into the request's top-level `tools`
// and removes those items from `input`. Codex 0.173+ ships its tools (exec, wait, spawn_agent, MCP namespaces)
// that way instead of in `tools`. Only OpenAI proper reads the item; the Zed, Claude and Chat Completions bridges
// and third-party OpenAI-compatible upstreams (Gemini, ...) only look at `tools`, so without this the model is
// told it has no tools. Top-level `tools` is the older Codex shape that every upstream accepts.
// Tools already present at top level win (matched by type, namespace-aware name). It returns how many tools it
// added; j is edited in place and is left alone when it carries no such item.
func HoistAdditionalTools(j *jsonx.Object) int {
	in := j.Arr("input")
	var hoisted []any
	keep := make([]any, 0, len(in))
	found := false
	for _, it := range in {
		if o, ok := it.(*jsonx.Object); ok && o.Str("type") == "additional_tools" {
			found = true
			hoisted = append(hoisted, o.Arr("tools")...)
			continue
		}
		keep = append(keep, it)
	}
	if !found {
		return 0
	}
	j.Set("input", keep)
	tools := j.Arr("tools")
	seen := map[string]bool{}
	for _, t := range tools {
		seen[toolKey(t)] = true
	}
	added := 0
	for _, t := range hoisted {
		if k := toolKey(t); !seen[k] {
			seen[k] = true
			tools = append(tools, t)
			added++
		}
	}
	if added > 0 || j.Has("tools") {
		j.Set("tools", tools)
	}
	return added
}

func toolKey(t any) string {
	o, ok := t.(*jsonx.Object)
	if !ok {
		return ""
	}
	return o.Str("type") + "\x00" + o.Str("name")
}
