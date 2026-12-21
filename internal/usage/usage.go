// Package usage reads the token counts out of a client-facing response as its bytes go out. It keeps numbers and the
// service tier the upstream echoed, never text. It is fed every write of a streamed response, so it stays cheap: one
// SSE line at most (capped), or a plain JSON body up to maxBody.
package usage

import (
	"bytes"
	"encoding/json"
)

const (
	maxLine = 1 << 20 // longer SSE lines are skipped, not parsed
	maxBody = 8 << 20 // larger plain JSON bodies are not parsed
)

// Usage holds the largest count seen for each field. Input counts cache reads and writes too; Cached and CacheWrite
// are parts of it. Known is true only once a usage object with both input and output counts was seen.
type Usage struct {
	Known       bool
	Input       int64
	Output      int64
	Cached      int64
	CacheWrite  int64
	Reasoning   int64
	ServiceTier string
}

const (
	modeUndecided = iota
	modeSSE
	modeJSON
)

// Scanner follows one response. Write always accepts every byte; call Result when the response is complete.
type Scanner struct {
	mode     int
	line     []byte
	lineOver bool
	body     []byte
	bodyOver bool
	u        Usage
}

// NewScanner returns a Scanner for one response.
func NewScanner() *Scanner { return &Scanner{} }

// Write feeds response bytes. It never fails.
func (s *Scanner) Write(p []byte) (int, error) {
	n := len(p)
	if s.mode == modeUndecided {
		i := 0
		for i < len(p) && (p[i] == ' ' || p[i] == '\t' || p[i] == '\r' || p[i] == '\n') {
			i++
		}
		if i == len(p) {
			return n, nil
		}
		s.mode = modeSSE
		if p[i] == '{' || p[i] == '[' {
			s.mode = modeJSON
		}
		p = p[i:]
	}
	if s.mode == modeJSON {
		if !s.bodyOver {
			if len(s.body)+len(p) > maxBody {
				s.bodyOver, s.body = true, nil
			} else {
				s.body = append(s.body, p...)
			}
		}
		return n, nil
	}
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			s.addLine(p)
			break
		}
		s.addLine(p[:i])
		s.endLine()
		p = p[i+1:]
	}
	return n, nil
}

// Result returns the usage seen so far. A plain JSON body is parsed here, once; a trailing SSE line is read here too.
func (s *Scanner) Result() Usage {
	switch s.mode {
	case modeJSON:
		if !s.bodyOver && len(s.body) > 0 {
			var m map[string]any
			if json.Unmarshal(s.body, &m) == nil {
				s.fold(m)
			}
		}
		s.body = nil
	case modeSSE:
		if len(s.line) > 0 {
			s.endLine()
		}
	}
	s.u.ServiceTier = cleanTier(s.u.ServiceTier)
	return s.u
}

func (s *Scanner) addLine(b []byte) {
	if s.lineOver {
		return
	}
	if len(s.line)+len(b) > maxLine {
		s.lineOver, s.line = true, nil
		return
	}
	s.line = append(s.line, b...)
}

func (s *Scanner) endLine() {
	if !s.lineOver && bytes.HasPrefix(s.line, []byte("data:")) && mayHaveUsage(s.line) {
		if ev := bytes.TrimSpace(s.line[5:]); len(ev) > 0 && !bytes.Equal(ev, []byte("[DONE]")) {
			var m map[string]any
			if json.Unmarshal(ev, &m) == nil {
				s.fold(m)
			}
		}
	}
	s.line, s.lineOver = s.line[:0], false
}

// fold looks where OpenAI chat, OpenAI Responses and Anthropic put usage and the service tier.
func (s *Scanner) fold(m map[string]any) {
	if t, ok := m["service_tier"].(string); ok && t != "" {
		s.u.ServiceTier = t
	}
	if u, ok := m["usage"].(map[string]any); ok {
		s.apply(u)
	}
	if r, ok := m["response"].(map[string]any); ok {
		if t, ok := r["service_tier"].(string); ok && t != "" {
			s.u.ServiceTier = t
		}
		if u, ok := r["usage"].(map[string]any); ok {
			s.apply(u)
		}
	}
	if msg, ok := m["message"].(map[string]any); ok {
		if u, ok := msg["usage"].(map[string]any); ok {
			s.apply(u)
		}
	}
}

// apply merges one usage object. OpenAI chat: prompt_tokens / completion_tokens (prompt includes cached). OpenAI
// Responses: input_tokens / output_tokens. Anthropic: input_tokens excludes cache reads and writes, so they are added.
func (s *Scanner) apply(u map[string]any) {
	in, okIn := num(u, "prompt_tokens", "input_tokens")
	out, okOut := num(u, "completion_tokens", "output_tokens")
	if !okIn && !okOut {
		return
	}
	cr := numKey(u, "cache_read_input_tokens")
	cw := numKey(u, "cache_creation_input_tokens")
	cached := cr + sub(u, "prompt_tokens_details", "cached_tokens") + sub(u, "input_tokens_details", "cached_tokens")
	reasoning := sub(u, "completion_tokens_details", "reasoning_tokens") + sub(u, "output_tokens_details", "reasoning_tokens")
	s.u.Known = s.u.Known || (okIn && okOut)
	s.u.Input = max64(s.u.Input, in+cr+cw)
	s.u.Output = max64(s.u.Output, out)
	s.u.Cached = max64(s.u.Cached, cached)
	// OpenAI-style details are already included in the input total.
	cw = max64(cw, sub(u, "prompt_tokens_details", "cache_write_tokens"))
	cw = max64(cw, sub(u, "input_tokens_details", "cache_write_tokens"))
	s.u.CacheWrite = max64(s.u.CacheWrite, cw)
	s.u.Reasoning = max64(s.u.Reasoning, reasoning)
}

func num(m map[string]any, keys ...string) (int64, bool) {
	for _, k := range keys {
		if f, ok := m[k].(float64); ok {
			return int64(f), true
		}
	}
	return 0, false
}

func numKey(m map[string]any, k string) int64 {
	v, _ := num(m, k)
	return v
}

func sub(m map[string]any, obj, key string) int64 {
	if o, ok := m[obj].(map[string]any); ok {
		return numKey(o, key)
	}
	return 0
}

// mayHaveUsage is a prefilter: a data line without these words cannot carry usage or a tier, so it is not parsed.
func mayHaveUsage(line []byte) bool {
	return bytes.Contains(line, []byte(`"usage"`)) || bytes.Contains(line, []byte(`"service_tier"`))
}

// cleanTier keeps a tier name only when it is short and plain (lowercase letters and underscores), so no other text
// from an upstream body can reach the ledger.
func cleanTier(s string) string {
	if len(s) == 0 || len(s) > 24 {
		return ""
	}
	for _, c := range s {
		if !((c >= 'a' && c <= 'z') || c == '_') {
			return ""
		}
	}
	return s
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
