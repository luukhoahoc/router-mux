package server

import (
	"net/http/httptest"
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/config"
	"github.com/LuuKhoaHoc/router-mux/internal/usage"
)

func recWith(stream string) *recorder {
	rec := &recorder{ResponseWriter: httptest.NewRecorder(), us: usage.NewScanner()}
	_, _ = rec.Write([]byte(stream))
	return rec
}

func fields(kv []any) map[string]any {
	m := map[string]any{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

const priced = "data: {\"choices\":[],\"service_tier\":\"default\",\"usage\":{\"prompt_tokens\":1000000,\"completion_tokens\":500000}}\n\n"

func TestUsageFieldsPricedFromConfig(t *testing.T) {
	sec := config.Table{"m": map[string]any{"input": 1.0, "output": 2.0}}
	kv := fields(usageFields(recWith(priced), &reqInfo{upstreamModel: "m"}, sec))
	if kv["usage_known"] != true || kv["cost_status"] != "known" || kv["price_origin"] != "config" {
		t.Fatalf("kv = %v", kv)
	}
	if c, _ := kv["cost_usd"].(float64); c != 2.0 {
		t.Fatalf("cost = %v, want 2.0 (1M in at $1 + 0.5M out at $2)", kv["cost_usd"])
	}
}

func TestUsageFieldsStayNilWhenUpstreamSentNoUsage(t *testing.T) {
	stream := "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n"
	kv := fields(usageFields(recWith(stream), &reqInfo{upstreamModel: "m"}, config.Table{}))
	if kv["usage_known"] != false || kv["in_tok"] != nil || kv["cost_usd"] != nil || kv["cost_status"] != "unknown_usage" {
		t.Fatalf("kv = %v", kv)
	}
}

func TestUnpricedModelIsUnknownNotZero(t *testing.T) {
	kv := fields(usageFields(recWith(priced), &reqInfo{upstreamModel: "nobody/none-1"}, config.Table{}))
	if kv["cost_status"] != "unknown_price" || kv["cost_usd"] != nil || kv["in_tok"] != int64(1000000) {
		t.Fatalf("kv = %v", kv)
	}
}

func TestFastConfirmedOnlyWhenUpstreamEchoesPriority(t *testing.T) {
	on := true
	for _, tc := range []struct {
		tier string
		want any
	}{{"priority", true}, {"default", false}} {
		stream := "data: {\"service_tier\":\"" + tc.tier + "\",\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":1}}\n\n"
		kv := fields(usageFields(recWith(stream), &reqInfo{fast: &on, fastRequested: &on}, config.Table{}))
		if kv["fast_confirmed"] != tc.want {
			t.Fatalf("tier %s: fast_confirmed = %v, want %v", tc.tier, kv["fast_confirmed"], tc.want)
		}
	}
}
