package claudemsg

import (
	"strings"
	"testing"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

func TestScrubSystemRewritesWorkspaceRootLabel(t *testing.T) {
	sys := []any{jsonx.Obj("type", "text", "text", "<env>\n  Workspace root folder: /tmp\n</env>")}
	ScrubSystem(sys)
	got := sys[0].(*jsonx.Object).Str("text")
	if strings.Contains(got, "Workspace root folder:") || !strings.Contains(got, "Project root: /tmp") {
		t.Fatalf("label not rewritten: %q", got)
	}
}
