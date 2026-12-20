package pricing

import (
	"math"
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/config"
)

func TestConfigOverridesFallback(t *testing.T) {
	sec := config.Table{"claude-sonnet-5-5": map[string]any{"input": 1.0, "output": 2.0}}
	p, ok := Lookup(sec, "claude-sonnet-5-5")
	if !ok || p.Origin != "config" || p.Input != 1 || p.Output != 2 {
		t.Fatalf("config must win: ok=%v %+v", ok, p)
	}
	if p.HasCacheRead || p.HasCacheWrite {
		t.Fatalf("missing cache prices must stay unknown, not default to the input price: %+v", p)
	}
}

func TestConfigNeedsInputAndOutput(t *testing.T) {
	sec := config.Table{"m": map[string]any{"input": 1.0}}
	if _, ok := Lookup(sec, "m"); ok {
		t.Fatal("a partial config price must not be used")
	}
}

func TestFallbackStripsProviderPrefix(t *testing.T) {
	p, ok := Lookup(config.Table{}, "openai/gpt-4o-mini")
	if !ok || p.Origin != "fallback" || p.Input != 0.30 || p.Output != 1.20 || p.CacheRead != 0.15 || !p.HasCacheRead {
		t.Fatalf("fallback lookup: ok=%v %+v", ok, p)
	}
	if p.Source == "" || p.AsOf == "" {
		t.Fatalf("fallback must carry its source and date: %+v", p)
	}
}

func TestUnknownModelHasNoPrice(t *testing.T) {
	if _, ok := Lookup(config.Table{}, "nobody/none-1"); ok {
		t.Fatal("unknown model must be unknown, not zero")
	}
}

func TestFallbackFileIsLoaded(t *testing.T) {
	if len(fallback) < 5 {
		t.Fatalf("fallback has %d models", len(fallback))
	}
}

func TestCostSplitsCacheReadsAndOutput(t *testing.T) {
	p := Price{Input: 2, Output: 10, CacheRead: 0.10, CacheWrite: 2.5, HasCacheRead: true, HasCacheWrite: true}
	c, ok := p.Cost(1000, 100, 400, 0) // 600*2 + 400*0.10 + 100*10 = 2240 per million
	if !ok || math.Abs(c-0.00224) > 1e-12 {
		t.Fatalf("cost %v ok %v", c, ok)
	}
}

func TestCacheCountsWithoutCachePriceAreUnpriced(t *testing.T) {
	p := Price{Input: 1, Output: 1}
	if _, ok := p.Cost(100, 10, 50, 0); ok {
		t.Fatal("cache reads without a cache read price must not be priced as zero")
	}
	if _, ok := p.Cost(100, 10, 0, 50); ok {
		t.Fatal("cache writes without a cache write price must not be priced as zero")
	}
	if _, ok := p.Cost(100, 10, 0, 0); !ok {
		t.Fatal("no cache counts needs no cache price")
	}
}

func TestCostRefusesWhatThePriceCannotCover(t *testing.T) {
	p := Price{Input: 0.10, Output: 0.5, MaxInput: 100000}
	if _, ok := p.Cost(150000, 10, 0, 0); ok {
		t.Fatal("prompt over the tier limit must not be priced")
	}
	if _, ok := p.Cost(10, 1, 20, 0); ok {
		t.Fatal("cached larger than input is inconsistent and must not be priced")
	}
}
