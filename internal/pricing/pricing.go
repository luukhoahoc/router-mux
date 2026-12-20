// Package pricing turns token counts into a cost estimate in USD. A price comes from the config table
// [pricing."<model>"] first, then from fallback.json, a snapshot of the vendors' public list prices taken from their
// pricing pages on the date in as_of. Nothing here touches the network: a request never waits for a price.
package pricing

import (
	_ "embed"
	"encoding/json"
	"strings"

	"github.com/LuuKhoaHoc/router-mux/internal/config"
)

//go:embed fallback.json
var fallbackRaw []byte

// Price is USD per million tokens. A zero MaxInput means no prompt-size limit; above it the vendor charges another tier,
// so the estimate is not made.
type Price struct {
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cache_read"`
	CacheWrite float64 `json:"cache_write"`
	MaxInput   int64   `json:"max_input"`
	Source     string  `json:"source"`
	AsOf       string  `json:"as_of"`
	Origin     string  `json:"-"` // "config" or "fallback"
	// HasCacheRead and HasCacheWrite say a cache price is known. Without it, a request with cache tokens is unpriced.
	HasCacheRead, HasCacheWrite bool `json:"-"`
}

var fallback = func() map[string]Price {
	var f struct {
		Models map[string]Price `json:"models"`
	}
	if err := json.Unmarshal(fallbackRaw, &f); err != nil {
		panic("pricing: fallback.json: " + err.Error())
	}
	for id, p := range f.Models {
		p.Origin = "fallback"
		p.HasCacheRead, p.HasCacheWrite = p.CacheRead > 0, p.CacheWrite > 0
		f.Models[id] = p
	}
	return f.Models
}()

// Lookup returns the price for a routed model id such as "claude-sonnet-5-5" or "cx/gpt-6-luna". section is the
// [pricing] config table: keys are model ids, values have input, output (required) and cache_read, cache_write,
// max_input, source, as_of (optional). ok=false means unknown; callers show that and never assume zero.
func Lookup(section config.Table, model string) (Price, bool) {
	ids := candidates(model)
	for _, id := range ids {
		if p, ok := fromConfig(section, id); ok {
			return p, true
		}
	}
	for _, id := range ids {
		if p, ok := fallback[id]; ok {
			return p, true
		}
	}
	return Price{}, false
}

// Cost estimates USD for one request. input includes cached and cache-write tokens. ok=false when the price cannot
// cover these counts: prompt over MaxInput, or cached counts larger than input.
func (p Price) Cost(input, output, cached, cacheWrite int64) (float64, bool) {
	if (cached > 0 && !p.HasCacheRead) || (cacheWrite > 0 && !p.HasCacheWrite) {
		return 0, false // no price for these cache counts: unknown, never zero
	}
	if p.MaxInput > 0 && input > p.MaxInput {
		return 0, false
	}
	plain := input - cached - cacheWrite
	if plain < 0 {
		return 0, false
	}
	usd := float64(plain)*p.Input + float64(cached)*p.CacheRead + float64(cacheWrite)*p.CacheWrite + float64(output)*p.Output
	return usd / 1e6, true
}

func candidates(model string) []string {
	out := []string{model}
	if i := strings.LastIndex(model, "/"); i >= 0 {
		out = append(out, model[i+1:])
	}
	return out
}

func fromConfig(section config.Table, id string) (Price, bool) {
	t, ok := section[id].(map[string]any)
	if !ok {
		return Price{}, false
	}
	in, okIn := num(t["input"])
	out, okOut := num(t["output"])
	if !okIn || !okOut {
		return Price{}, false
	}
	p := Price{Input: in, Output: out, Origin: "config", Source: "config"}
	if v, ok := num(t["cache_read"]); ok {
		p.CacheRead, p.HasCacheRead = v, true
	}
	if v, ok := num(t["cache_write"]); ok {
		p.CacheWrite, p.HasCacheWrite = v, true
	}
	if v, ok := num(t["max_input"]); ok {
		p.MaxInput = int64(v)
	}
	if s, ok := t["source"].(string); ok && s != "" {
		p.Source = s
	}
	if s, ok := t["as_of"].(string); ok {
		p.AsOf = s
	}
	return p, true
}

func num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	}
	return 0, false
}
