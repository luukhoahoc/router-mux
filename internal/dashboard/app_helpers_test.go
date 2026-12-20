package dashboard

import (
	"os/exec"
	"testing"
)

// TestAppHelpers runs the Node checks for the pure helpers in static/app.js. It skips when node is not installed,
// so go test stays runnable on machines without it.
func TestAppHelpers(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; skipping app_helpers.test.mjs")
	}
	out, err := exec.Command(node, "--test", "app_helpers.test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node --test failed: %v\n%s", err, out)
	}
}
