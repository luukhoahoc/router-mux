package providers

import "testing"

func TestAnthropicNormalizeModel(t *testing.T) {
	p := &Anthropic{}
	cases := map[string]string{
		"claude-haiku-5-5":   "claude-haiku-5-5",
		"claude-haiku-5.5":   "claude-haiku-5-5",
		"haiku-5.5":          "claude-haiku-5-5",
		"haiku-5-5":          "claude-haiku-5-5",
		"sonnet-5.5":         "claude-sonnet-5-5",
		"opus-4.6":           "claude-opus-4-6",
		"fable-5.1":          "claude-fable-5-1",
		"cx/gpt-6.2-sol":     "cx/gpt-6.2-sol",
		"cx/gpt-6-luna[1m]":  "cx/gpt-6-luna[1m]",
		"ag/claude-opus-5-5": "ag/claude-opus-5-5",
		"gpt-6.1-sol":        "gpt-6.1-sol",
	}
	for in, want := range cases {
		if got := p.NormalizeModel(in); got != want {
			t.Errorf("NormalizeModel(%q) = %q, want %q", in, got, want)
		}
	}
}
