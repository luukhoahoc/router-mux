package usage

import (
	"strings"
	"testing"
)

func feed(parts ...string) Usage {
	s := NewScanner()
	for _, p := range parts {
		_, _ = s.Write([]byte(p))
	}
	return s.Result()
}

func TestChatStreamUsageFromFinalChunk(t *testing.T) {
	got := feed(
		"data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}],\"service_tier\":\"default\"}\n\n",
		"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":5,\"prompt_tokens_details\":{\"cached_tokens\":4,\"cache_write_tokens\":3},\"completion_tokens_details\":{\"reasoning_tokens\":2}}}\n\n",
		"data: [DONE]\n\n",
	)
	want := Usage{Known: true, Input: 12, Output: 5, Cached: 4, CacheWrite: 3, Reasoning: 2, ServiceTier: "default"}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestLineSplitAcrossWrites(t *testing.T) {
	got := feed("data: {\"usage\":{\"prompt_tok", "ens\":3,\"completion_tokens\":2}}\n")
	if !got.Known || got.Input != 3 || got.Output != 2 {
		t.Fatalf("got %+v", got)
	}
}

func TestResponsesCompletedEchoesTier(t *testing.T) {
	got := feed("event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"service_tier\":\"priority\",\"usage\":{\"input_tokens\":100,\"output_tokens\":20,\"input_tokens_details\":{\"cached_tokens\":60,\"cache_write_tokens\":9},\"output_tokens_details\":{\"reasoning_tokens\":8}}}}\n\n")
	want := Usage{Known: true, Input: 100, Output: 20, Cached: 60, CacheWrite: 9, Reasoning: 8, ServiceTier: "priority"}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestAnthropicAddsCacheToInputAndTakesLatestOutput(t *testing.T) {
	got := feed(
		"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":25,\"cache_read_input_tokens\":100,\"cache_creation_input_tokens\":0,\"output_tokens\":1}}}\n\n",
		"event: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":50}}\n\n",
	)
	want := Usage{Known: true, Input: 125, Output: 50, Cached: 100}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestPlainJSONBodySplitAcrossWrites(t *testing.T) {
	got := feed("{\"id\":\"x\",\"service_tier\":\"priority\",", "\"usage\":{\"prompt_tokens\":7,\"completion_tokens\":3}}")
	if !got.Known || got.Input != 7 || got.Output != 3 || got.ServiceTier != "priority" {
		t.Fatalf("got %+v", got)
	}
}

func TestNoUsageStaysUnknown(t *testing.T) {
	got := feed("data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\ndata: [DONE]\n\n")
	if got.Known || got.Input != 0 || got.Output != 0 {
		t.Fatalf("no usage must stay unknown, got %+v", got)
	}
}

func TestPartialAnthropicUsageIsNotKnown(t *testing.T) {
	got := feed("data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":25}}}\n\n")
	if got.Known {
		t.Fatalf("input without output must not count as known: %+v", got)
	}
}

func TestOversizedLineIsSkipped(t *testing.T) {
	big := "data: {\"pad\":\"" + strings.Repeat("a", 2<<20) + "\",\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":1}}\n"
	got := feed(big, "data: {\"usage\":{\"prompt_tokens\":9,\"completion_tokens\":4}}\n")
	if !got.Known || got.Input != 9 || got.Output != 4 {
		t.Fatalf("oversized line must be skipped and the next event still read: %+v", got)
	}
}

func TestResultIsIdempotent(t *testing.T) {
	s := NewScanner()
	_, _ = s.Write([]byte("data: {\"usage\":{\"prompt_tokens\":2,\"completion_tokens\":1}}"))
	first := s.Result()
	if second := s.Result(); second != first || !first.Known {
		t.Fatalf("first %+v second %+v", first, second)
	}
}
