package claudemsg

import "testing"

func TestRestoreVisualizeRefs(t *testing.T) {
	const ref = `{"path":"/tmp/a.html","mode":"wide","title":"Kho"}`
	const want = "Done.\n\n\ue200visualize\ue202" + ref + "\ue201"
	for _, in := range []string{"Done.\n\nvisualize" + ref, want} {
		if got := restoreVisualizeRefs(in); got != want {
			t.Errorf("restoreVisualizeRefs(%q) = %q, want %q", in, got, want)
		}
	}
	for _, in := range []string{"Call visualize" + ref + " to show it.", `visualize{"path":"<absolute-path>/<title>.html"}`} {
		if got := restoreVisualizeRefs(in); got != in {
			t.Errorf("changed %q to %q", in, got)
		}
	}
}
