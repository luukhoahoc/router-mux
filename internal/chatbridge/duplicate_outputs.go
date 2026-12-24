package chatbridge

import (
	"slices"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

// MergeDuplicateOutputs leaves one output per tool call. Codex's exec notify() sends extra outputs under the
// same call_id, which OpenAI accepts, while Anthropic answers 400 to a second tool_result.
// An extra output in the same batch of outputs is appended to the first one. A later one loses its call_id, so
// the bridges pass it on as plain text, and waits until no other call is still unanswered. It returns how many
// extra outputs it handled.
func MergeDuplicateOutputs(j *jsonx.Object) int {
	input := j.Arr("input")
	result := make([]any, 0, len(input))
	batch := map[string]*jsonx.Object{} // first outputs since the last item that was not an output
	answered := map[string]bool{}
	open := map[string]bool{}
	var late []any
	extra := 0
	flush := func() {
		result = append(result, late...)
		late = nil
	}
	for _, item := range input {
		o, _ := item.(*jsonx.Object)
		id := o.Str("call_id")
		switch o.Str("type") {
		case "function_call_output", "custom_tool_call_output":
			switch {
			case id == "":
				result = append(result, item)
			case !answered[id]:
				answered[id] = true
				batch[id] = o
				delete(open, id)
				result = append(result, item)
			case batch[id] != nil:
				batch[id].Set("output", append(outputParts(batch[id].Val("output")), outputParts(o.Val("output"))...))
				extra++
			default:
				o.Delete("call_id")
				late = append(late, item)
				extra++
			}
		case "function_call", "custom_tool_call":
			clear(batch)
			open[id] = true
			result = append(result, item)
		case "message", "", "agent_message":
			clear(batch)
			clear(open) // the turn moved on, so an unanswered call was interrupted
			flush()
			result = append(result, item)
		default:
			clear(batch)
			result = append(result, item)
		}
		if len(open) == 0 {
			flush()
		}
	}
	flush()
	if extra > 0 {
		j.Set("input", slices.Clip(result))
	}
	return extra
}

func outputParts(output any) []any {
	if text, ok := output.(string); ok {
		if text == "" {
			return []any{}
		}
		return []any{jsonx.Obj("type", "input_text", "text", text)}
	}
	parts, _ := output.([]any)
	return slices.Clone(parts)
}
