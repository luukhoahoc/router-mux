package providers

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LuuKhoaHoc/router-mux/internal/config"
)

const renewedLogin = `{"claudeAiOauth":{"accessToken":"tok_new","expiresAt":4102444800000}}`

// fakeClaude writes a stand-in for refresh_cmd: it counts its runs in the returned file, then runs body.
func fakeClaude(t *testing.T, body string) (cmd, runs string) {
	t.Helper()
	dir := t.TempDir()
	cmd, runs = filepath.Join(dir, "claude"), filepath.Join(dir, "runs")
	if err := os.WriteFile(cmd, []byte("#!/bin/sh\necho run >>'"+runs+"'\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return cmd, runs
}

// renew is a fakeClaude body that saves a new login where Claude Code would.
const renew = `printf '%s' '` + renewedLogin + `' >"$CLAUDE_CONFIG_DIR/.credentials.json"`

func countRuns(runs string) int {
	b, _ := os.ReadFile(runs)
	return strings.Count(string(b), "run")
}

func expiredLogin(t *testing.T) string {
	return claudeLoginFile(t, "tok_old", time.Now().Add(-time.Hour))
}

func TestClaudeRefreshRunsOnceForConcurrentRequests(t *testing.T) {
	cmd, runs := fakeClaude(t, "sleep 0.3\n"+renew)
	cfg := config.Table{"credentials_file": expiredLogin(t), "refresh_cmd": cmd, "token_cmd": "/bin/echo tok_cmd"}

	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// A fresh provider each time, as after a config reload.
			if got, err := NewAnthropic("claude", cfg, true).token(); err != nil || got != "tok_new" {
				t.Errorf("token() = %q, %v; want tok_new", got, err)
			}
		}()
	}
	wg.Wait()
	if n := countRuns(runs); n != 1 {
		t.Fatalf("refresh_cmd ran %d times; want 1", n)
	}
}

func TestClaudeRefreshNotRunForAValidOrMissingLogin(t *testing.T) {
	cmd, runs := fakeClaude(t, renew)
	valid := claudeLoginFile(t, "tok_file", time.Now().Add(time.Hour))
	if got, err := NewAnthropic("claude", config.Table{"credentials_file": valid, "refresh_cmd": cmd}, true).token(); err != nil || got != "tok_file" {
		t.Fatalf("token() = %q, %v; want tok_file", got, err)
	}
	missing := filepath.Join(t.TempDir(), ".credentials.json")
	if _, err := NewAnthropic("claude", config.Table{"credentials_file": missing, "refresh_cmd": cmd}, true).token(); err == nil {
		t.Fatal("token() succeeded without a login")
	}
	if n := countRuns(runs); n != 0 {
		t.Fatalf("refresh_cmd ran %d times; want 0", n)
	}
}

func TestClaudeRefreshFailureFallsBackAndBacksOff(t *testing.T) {
	cmd, runs := fakeClaude(t, "exit 1")
	file := expiredLogin(t)

	p := NewAnthropic("claude", config.Table{"credentials_file": file, "refresh_cmd": cmd, "token_cmd": "/bin/echo tok_cmd"}, true)
	for range 3 {
		if got, err := p.token(); err != nil || got != "tok_cmd" {
			t.Fatalf("token() = %q, %v; want tok_cmd", got, err)
		}
	}
	if n := countRuns(runs); n != 1 {
		t.Fatalf("refresh_cmd ran %d times; want 1", n)
	}
	p = NewAnthropic("claude", config.Table{"credentials_file": file, "refresh_cmd": cmd}, true)
	if _, err := p.token(); err == nil || !strings.Contains(err.Error(), "claude auth login") {
		t.Fatalf("err = %v; want it to name claude auth login", err)
	}
}

func TestClaudeRefreshOutlivesTheRequestThatStartedIt(t *testing.T) {
	old := refreshWait
	refreshWait = 100 * time.Millisecond
	defer func() { refreshWait = old }()

	cmd, runs := fakeClaude(t, "sleep 1\n"+renew)
	p := NewAnthropic("claude", config.Table{"credentials_file": expiredLogin(t), "refresh_cmd": cmd}, true)

	start := time.Now()
	for range 2 {
		if _, err := p.token(); err == nil {
			t.Fatal("token() succeeded before the command finished")
		}
	}
	if waited := time.Since(start); waited > 700*time.Millisecond {
		t.Fatalf("waited %s on a slow command", waited)
	}
	// The command is left running and saves the login.
	deadline := time.Now().Add(5 * time.Second)
	for {
		if got, err := p.claudeCodeToken(); err == nil && got == "tok_new" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the slow command never saved the login")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if n := countRuns(runs); n != 1 {
		t.Fatalf("refresh_cmd ran %d times; want 1", n)
	}
}

func TestClaudeRefreshStuckCommandIsStoppedAndRetried(t *testing.T) {
	lifetime, retry := refreshLifetime, refreshRetryAfter
	refreshLifetime, refreshRetryAfter = 300*time.Millisecond, 0
	defer func() { refreshLifetime, refreshRetryAfter = lifetime, retry }()

	// The first run hangs, the second renews.
	cmd, runs := fakeClaude(t, `if [ ! -f "$CLAUDE_CONFIG_DIR/hung" ]; then : >"$CLAUDE_CONFIG_DIR/hung"; exec sleep 30; fi`+"\n"+renew)
	p := NewAnthropic("claude", config.Table{"credentials_file": expiredLogin(t), "refresh_cmd": cmd}, true)

	start := time.Now()
	if _, err := p.token(); err == nil {
		t.Fatal("token() succeeded on a hung command")
	}
	if waited := time.Since(start); waited > 5*time.Second {
		t.Fatalf("waited %s on a hung command", waited)
	}
	if got, err := p.token(); err != nil || got != "tok_new" {
		t.Fatalf("token() = %q, %v; want tok_new", got, err)
	}
	if n := countRuns(runs); n != 2 {
		t.Fatalf("refresh_cmd ran %d times; want 2", n)
	}
}

func TestClaudeRefreshChangedCommandSkipsTheBackoff(t *testing.T) {
	broken, _ := fakeClaude(t, "exit 1")
	fixed, runs := fakeClaude(t, renew)
	file := expiredLogin(t)

	if _, err := NewAnthropic("claude", config.Table{"credentials_file": file, "refresh_cmd": broken}, true).token(); err == nil {
		t.Fatal("token() succeeded with a failing command")
	}
	if got, err := NewAnthropic("claude", config.Table{"credentials_file": file, "refresh_cmd": fixed}, true).token(); err != nil || got != "tok_new" {
		t.Fatalf("token() = %q, %v; want tok_new", got, err)
	}
	if n := countRuns(runs); n != 1 {
		t.Fatalf("the new command ran %d times; want 1", n)
	}
}

func TestClaudeRefreshEnv(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "/elsewhere")
	for _, name := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "CLAUDE_CODE_OAUTH_TOKEN"} {
		t.Setenv(name, "x")
	}
	pinned := func(env []string) (dirs []string) {
		for _, kv := range env {
			name, value, _ := strings.Cut(kv, "=")
			if strings.HasPrefix(name, "ANTHROPIC_") || name == "CLAUDE_CODE_OAUTH_TOKEN" {
				t.Errorf("%s reaches the command", name)
			}
			if name == "CLAUDE_CONFIG_DIR" {
				dirs = append(dirs, value)
			}
		}
		return dirs
	}
	if got := pinned(refreshEnv(filepath.Join(home, ".claude", ".credentials.json"))); len(got) != 0 {
		t.Errorf("default login: CLAUDE_CONFIG_DIR = %v; want unset", got)
	}
	if got := pinned(refreshEnv(filepath.Join(home, "work", ".credentials.json"))); !slices.Equal(got, []string{filepath.Join(home, "work")}) {
		t.Errorf("other login: CLAUDE_CONFIG_DIR = %v; want its directory", got)
	}
}
