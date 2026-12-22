package claudemsg

import (
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

func TestEffortNoneByModelVersion(t *testing.T) {
	const low = `{"thinking":{"type":"adaptive","display":"summarized"},"output_config":{"effort":"low"}}`
	const off = `{"thinking":{"type":"disabled"}}`
	for model, want := range map[string]string{
		"claude-opus-5-6":          low,
		"claude-sonnet-5-6":        low,
		"claude-sonnet-5-6[1m]":    low,
		"claude-opus-5-10":         low,
		"claude-sonnet-6":          low,
		"claude-opus-5-5":          `{}`,
		"claude-sonnet-5-5":        `{"thinking":{"type":"between_tools"}}`,
		"claude-opus-5":            off,
		"claude-sonnet-5-20260601": off,
		"claude-haiku-5-5":         off,
	} {
		if got := string(jsonx.MustMarshal(EffortFields("none", model))); got != want {
			t.Errorf("%s: got %s, want %s", model, got, want)
		}
	}
}
