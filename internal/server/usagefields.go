package server

import (
	"github.com/LuuKhoaHoc/router-mux/internal/config"
	"github.com/LuuKhoaHoc/router-mux/internal/pricing"
	"github.com/LuuKhoaHoc/router-mux/internal/usage"
)

// usageFields are the ledger keys for token usage, estimated cost, and what the router asked for against what it sent.
// A value the upstream never reported is nil (JSON null), never 0.
func usageFields(rec *recorder, info *reqInfo, pricingSec config.Table) []any {
	var u usage.Usage
	if rec.us != nil {
		u = rec.us.Result()
	}
	var in, out, cached, cacheWrite, reasoning, cost, origin, asOf any
	costStatus := "unknown_usage"
	if u.Known {
		in, out, cached, cacheWrite, reasoning = u.Input, u.Output, u.Cached, u.CacheWrite, u.Reasoning
		costStatus = "unknown_price"
		if p, ok := pricing.Lookup(pricingSec, info.upstreamModel); ok {
			origin, asOf = p.Origin, nilIfEmpty(p.AsOf)
			costStatus = "unpriced"
			if c, ok := p.Cost(u.Input, u.Output, u.Cached, u.CacheWrite); ok {
				cost, costStatus = c, "known"
			}
		}
	}
	// fast is only confirmed when the upstream echoes the priority tier back; mux sending it is not enough.
	var fastConfirmed any
	if info.fast != nil && *info.fast {
		fastConfirmed = u.ServiceTier == "priority"
	}
	return []any{
		"usage_known", u.Known,
		"in_tok", in, "out_tok", out, "cached_tok", cached, "cache_write_tok", cacheWrite, "reasoning_tok", reasoning,
		"service_tier", nilIfEmpty(u.ServiceTier),
		"cost_usd", cost, "cost_status", costStatus, "price_origin", origin, "price_as_of", asOf,
		"upstream_model", nilIfEmpty(info.upstreamModel),
		"effort_requested", nilIfEmpty(info.effortRequested),
		"fast_requested", boolAny(info.fastRequested),
		"fast_confirmed", fastConfirmed,
	}
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func boolAny(p *bool) any {
	if p == nil {
		return nil
	}
	return *p
}
