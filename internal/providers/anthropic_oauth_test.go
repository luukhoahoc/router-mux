package providers

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LuuKhoaHoc/router-mux/internal/config"
)

// claudeLoginFile writes a Claude Code login file with the given access token and expiry, and returns its path.
func claudeLoginFile(t *testing.T, token string, expires time.Time) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), ".credentials.json")
	body := fmt.Sprintf(`{"claudeAiOauth":{"accessToken":"%s","expiresAt":%d}}`, token, expires.UnixMilli())
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestClaudeOAuthTokenPrefersClaudeCodeFile(t *testing.T) {
	file := claudeLoginFile(t, "tok_file", time.Now().Add(time.Hour))
	p := NewAnthropic("claude", config.Table{"credentials_file": file, "token_cmd": "/bin/echo tok_cmd"}, true)
	if got, err := p.token(); err != nil || got != "tok_file" {
		t.Fatalf("token() = %q, %v; want tok_file", got, err)
	}
}

func TestClaudeOAuthTokenFallsBackToTokenCmdWhenFileExpired(t *testing.T) {
	file := claudeLoginFile(t, "tok_file", time.Now().Add(-time.Hour))
	p := NewAnthropic("claude", config.Table{"credentials_file": file, "token_cmd": "/bin/echo tok_cmd"}, true)
	if got, err := p.token(); err != nil || got != "tok_cmd" {
		t.Fatalf("token() = %q, %v; want tok_cmd", got, err)
	}
}

func TestClaudeOAuthTokenWithoutFileOrCmdReportsLogin(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.json")
	p := NewAnthropic("claude", config.Table{"credentials_file": missing}, true)
	if _, err := p.token(); err == nil || !strings.Contains(err.Error(), "no Claude Code login found") {
		t.Fatalf("err = %v; want no Claude Code login message", err)
	}
}
