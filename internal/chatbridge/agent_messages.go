package chatbridge

import (
	"strings"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

// unreadable replaces OpenAI ciphertext sent to a model that cannot decrypt it, so the gap is visible instead of silent.
const unreadable = "[inter-agent message encrypted by OpenAI: this model cannot read it]"

// NormalizeAgentMessages repairs Codex multi_agent_v2 `agent_message` input items.
// Codex labels the task a parent sends `encrypted_content` even when the parent's model wrote plain text (every
// non-OpenAI parent does), and OpenAI then fails with invalid_encrypted_content: plain text becomes `input_text`.
// asMessage is for upstreams that do not know the item at all: it becomes a user message instead of being dropped.
// It returns the number of items changed; j is edited in place.
func NormalizeAgentMessages(j *jsonx.Object, asMessage bool) int {
	n := 0
	input := j.Arr("input")
	for i, it := range input {
		o, ok := it.(*jsonx.Object)
		if !ok || o.Str("type") != "agent_message" {
			continue
		}
		changed := asMessage
		content := o.Arr("content")
		for k, c := range content {
			p, ok := c.(*jsonx.Object)
			if !ok || p.Str("type") != "encrypted_content" {
				continue
			}
			text := p.Str("encrypted_content")
			// OpenAI ciphertext is a Fernet-style token: "gAAAA..." with no whitespace.
			if strings.HasPrefix(text, "gAAAA") && !strings.ContainsAny(text, " \t\r\n") {
				if !asMessage {
					continue
				}
				text = unreadable
			}
			content[k] = jsonx.Obj("type", "input_text", "text", text)
			changed = true
		}
		if asMessage {
			input[i] = jsonx.Obj("type", "message", "role", "user", "content", content)
		}
		if changed {
			n++
		}
	}
	return n
}
