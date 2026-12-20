package usage

import (
	"strings"
	"testing"
)

func TestServiceTierIsCleaned(t *testing.T) {
	if got := cleanTier("priority"); got != "priority" {
		t.Fatalf("plain tier dropped: %q", got)
	}
	if got := cleanTier("pri<script>"); got != "" {
		t.Fatalf("unsafe tier kept: %q", got)
	}
	if got := cleanTier(strings.Repeat("a", 40)); got != "" {
		t.Fatalf("overlong tier kept: %q", got)
	}
}
