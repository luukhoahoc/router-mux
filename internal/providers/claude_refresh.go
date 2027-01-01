package providers

// Renewing an expired Claude Code login. The mux never spends the refresh token itself: it runs refresh_cmd, the
// user's own Claude Code, which renews the login and saves it where every other reader of the file finds it.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/LuuKhoaHoc/router-mux/internal/paths"
	"github.com/LuuKhoaHoc/router-mux/internal/secrets"
)

var (
	refreshWait       = 60 * time.Second // how long requests wait on a running refresh
	refreshRetryAfter = 5 * time.Minute  // pause after a refresh that renewed nothing
	refreshLifetime   = 10 * time.Minute // far past any token exchange: a command still running is stuck, not saving
)

// refreshState is shared by every request, and by the providers rebuilt on a config reload, that use one login file.
type refreshState struct {
	mu       sync.Mutex
	done     chan struct{} // closed when the running command ends; nil while none runs
	started  time.Time
	failedAt time.Time
	failed   string // the refresh_cmd that failed: a changed one is tried at once
}

var refreshStates sync.Map // login file path -> *refreshState

// refreshLogin runs refresh_cmd once however many requests ask, and waits for it. No request ever kills the command:
// a client stopped between spending the refresh token and saving the new one loses the login.
func (p *Anthropic) refreshLogin() {
	file, command := p.credentialsFile(), p.Cfg().Str("refresh_cmd")
	v, _ := refreshStates.LoadOrStore(file, &refreshState{})
	s := v.(*refreshState)

	s.mu.Lock()
	if s.done == nil {
		// Another request may have renewed the login since the caller read it.
		if _, err := p.claudeCodeToken(); !errors.Is(err, errLoginExpired) ||
			(s.failed == command && time.Since(s.failedAt) < refreshRetryAfter) {
			s.mu.Unlock()
			return
		}
		cmd, err := p.refreshCommand(file)
		if err == nil {
			err = cmd.Start()
		}
		if err != nil {
			s.failedAt, s.failed = time.Now(), command
			s.mu.Unlock()
			fmt.Fprintf(os.Stderr, "[mux] refresh_cmd of provider '%s' could not start: %v\n", p.Name(), err)
			return
		}
		fmt.Fprintf(os.Stderr, "[mux] Claude login of provider '%s' expired, running refresh_cmd\n", p.Name())
		done := make(chan struct{})
		s.done, s.started = done, time.Now()
		stuck := time.AfterFunc(refreshLifetime, func() { _ = cmd.Process.Kill() })
		go func() {
			err := cmd.Wait()
			stuck.Stop()
			_ = os.RemoveAll(cmd.Dir)
			_, still := p.claudeCodeToken()

			s.mu.Lock()
			defer s.mu.Unlock()
			if still != nil {
				s.failedAt, s.failed = time.Now(), command
				// The command's output is not logged: it can carry credentials.
				fmt.Fprintf(os.Stderr, "[mux] refresh_cmd did not renew the Claude login (%v), next try in %s\n", err, refreshRetryAfter)
			} else {
				fmt.Fprintln(os.Stderr, "[mux] Claude login renewed")
			}
			s.done = nil
			close(done)
		}()
	}
	done, left := s.done, time.Until(s.started.Add(refreshWait))
	s.mu.Unlock()

	select {
	case <-done:
	case <-time.After(left):
	}
}

// refreshCommand builds refresh_cmd: it runs in an empty directory, so no project settings apply, and in an
// environment that leaves Claude Code nothing but the login file to authenticate with.
func (p *Anthropic) refreshCommand(file string) (*exec.Cmd, error) {
	argv, err := secrets.Split(p.Cfg().Str("refresh_cmd"))
	if err != nil {
		return nil, err
	}
	if len(argv) == 0 {
		return nil, errors.New("refresh_cmd is empty")
	}
	exe := argv[0]
	if !strings.Contains(exe, "/") {
		if exe = secrets.LookPath(exe); exe == "" {
			return nil, fmt.Errorf("%s: not found on PATH", argv[0])
		}
	}
	dir, err := os.MkdirTemp("", "router-mux-refresh-")
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, argv[1:]...)
	cmd.Dir = dir
	cmd.Env = refreshEnv(file)
	return cmd, nil
}

// refreshEnv drops the variables that would make Claude Code authenticate some other way, and points it at the
// directory of the login file. The default directory is left unset: setting it moves Claude Code's other state.
func refreshEnv(file string) []string {
	var env []string
	for _, kv := range secrets.ToolEnv() {
		switch name, _, _ := strings.Cut(kv, "="); name {
		case "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CONFIG_DIR":
		default:
			env = append(env, kv)
		}
	}
	if dir := filepath.Dir(file); dir != filepath.Dir(paths.Expand(defaultCredentialsFile)) {
		env = append(env, "CLAUDE_CONFIG_DIR="+dir)
	}
	return env
}
