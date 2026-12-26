package claudemsg

import "regexp"

// A visualize reference on its own line, with or without the invisible delimiters Codex renders it by.
var visualizeRef = regexp.MustCompile(`(?m)^\x{e200}?visualize\x{e202}?(\{"path":\s*"/[^"\n]+\.html"[^\n]*\})\x{e201}?[ \t]*$`)

// restoreVisualizeRefs puts the delimiters back: Claude writes the reference without them, so it shows as plain text.
func restoreVisualizeRefs(text string) string {
	return visualizeRef.ReplaceAllString(text, "\ue200visualize\ue202${1}\ue201")
}
