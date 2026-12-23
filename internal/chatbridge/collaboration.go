package chatbridge

import (
	"bytes"
	"net/http"
	"strings"

	"github.com/LuuKhoaHoc/router-mux/internal/jsonx"
)

// OpenAI reserves Codex's `collaboration` namespace and encrypts the `message` of its tools, so a child on another
// provider gets ciphertext it cannot read. Under another name the schema is ours to change and the message stays plain.
const (
	collaboration = "collaboration"
	collabAlias   = "mux_agents"
)

// AliasCollaboration renames that namespace (tools and earlier calls) and drops the `encrypted` marker. Call it after
// HoistAdditionalTools; true means the reply must go through CollaborationWriter. j is edited in place.
func AliasCollaboration(j *jsonx.Object) bool {
	found := false
	for _, t := range j.Arr("tools") {
		ns, ok := t.(*jsonx.Object)
		if !ok || ns.Str("type") != "namespace" || ns.Str("name") != collaboration {
			continue
		}
		ns.Set("name", collabAlias)
		found = true
		for _, f := range ns.Arr("tools") {
			v := f
			for _, k := range []string{"parameters", "properties", "message"} {
				o, ok := v.(*jsonx.Object)
				if !ok {
					v = nil
					break
				}
				v = o.Val(k)
			}
			if m, ok := v.(*jsonx.Object); ok {
				m.Delete("encrypted")
			}
		}
	}
	for _, it := range j.Arr("input") {
		if o, ok := it.(*jsonx.Object); ok && o.Str("type") == "function_call" && o.Str("namespace") == collaboration {
			o.Set("namespace", collabAlias)
			found = true
		}
	}
	return found
}

// restoreCalls gives aliased calls their real namespace back. The empty encrypted_function_args tells Codex the
// message is plain text, so it delivers it as input_text.
func restoreCalls(v any) {
	switch x := v.(type) {
	case *jsonx.Object:
		if x.Str("type") == "function_call" && x.Str("namespace") == collabAlias {
			x.Set("namespace", collaboration)
			x.Set("encrypted_function_args", []any{})
		}
		for _, k := range x.Keys() {
			restoreCalls(x.Val(k))
		}
	case []any:
		for _, e := range x {
			restoreCalls(e)
		}
	}
}

// restoreJSON rewrites the object inside one SSE line or one JSON body; anything else passes through.
func restoreJSON(b []byte) []byte {
	start, end := bytes.IndexByte(b, '{'), bytes.LastIndexByte(b, '}')+1
	if start < 0 || end <= start || !bytes.Contains(b, []byte(collabAlias)) {
		return b
	}
	j, err := jsonx.ParseObject(b[start:end])
	if err != nil {
		return b
	}
	restoreCalls(j)
	out := append([]byte{}, b[:start]...)
	return append(append(out, jsonx.MustMarshal(j)...), b[end:]...)
}

// CollaborationWriter undoes AliasCollaboration on a Responses reply: SSE line by line, a JSON body as a whole.
type CollaborationWriter struct {
	http.ResponseWriter
	buf []byte
}

func (w *CollaborationWriter) WriteHeader(code int) {
	w.Header().Del("Content-Length")
	w.ResponseWriter.WriteHeader(code)
}

func (w *CollaborationWriter) Write(b []byte) (int, error) {
	w.buf = append(w.buf, b...)
	if strings.Contains(w.Header().Get("Content-Type"), "application/json") {
		return len(b), nil
	}
	end := bytes.LastIndexByte(w.buf, '\n') + 1
	if end == 0 {
		return len(b), nil
	}
	var out []byte
	for _, line := range bytes.SplitAfter(w.buf[:end], []byte("\n")) {
		out = append(out, restoreJSON(line)...)
	}
	w.buf = append(w.buf[:0], w.buf[end:]...)
	w.Header().Del("Content-Length")
	_, err := w.ResponseWriter.Write(out)
	return len(b), err
}

// Close writes what is still buffered: a JSON body, or a last line without a newline.
func (w *CollaborationWriter) Close() error {
	if len(w.buf) == 0 {
		return nil
	}
	out := restoreJSON(w.buf)
	w.buf = nil
	w.Header().Del("Content-Length")
	_, err := w.ResponseWriter.Write(out)
	return err
}

func (w *CollaborationWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
