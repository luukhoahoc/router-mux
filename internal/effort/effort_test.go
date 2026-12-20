package effort

import (
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/config"
	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

func TestResolveDetailKeepsRequestedBeforeClamp(t *testing.T) {
	in := Inputs{Provider: "p", Model: "m", ProviderCfg: config.Table{"efforts": []any{"low", "medium"}}}
	level, source, requested := ResolveDetail(jsonx.NewObject(), "chat", nil, "xhigh", in)
	if level != "medium" || source != "suffix" || requested != "xhigh" {
		t.Fatalf("level=%q source=%q requested=%q", level, source, requested)
	}
	if l, s := Resolve(jsonx.NewObject(), "chat", nil, "xhigh", in); l != level || s != source {
		t.Fatalf("Resolve must agree with ResolveDetail: %q %q", l, s)
	}
}

func TestResolveNothingAsked(t *testing.T) {
	level, source, requested := ResolveDetail(jsonx.NewObject(), "chat", nil, "", Inputs{})
	if level != "" || source != "" || requested != "" {
		t.Fatalf("got %q %q %q", level, source, requested)
	}
}
