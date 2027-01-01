package terminal

import (
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/OpenKodo/kodo/internal/procutil"
	"github.com/creack/pty"
)

const maxBufferBytes = 64 * 1024

// Session wraps a real persistent interactive PTY shell bound to a workspace directory.
// State (cd, environment variables, virtualenvs, interactive processes) persists across commands.
type Session struct {
	mu       sync.Mutex
	Dir      string
	cmd      *exec.Cmd
	ptmx     *os.File
	stdin    io.WriteCloser
	stdout   io.ReadCloser
	buf      strings.Builder
	closed   bool
	onUpdate func()
}

// Start launches an interactive shell in dir (falling back to $HOME or / if dir doesn't exist).
// Uses a real POSIX PTY on macOS/Linux, with automatic piped shell fallback on Windows.
func Start(dir string, onUpdate func()) (*Session, error) {
	resolved := resolveDir(dir)
	shell := os.Getenv("SHELL")
	if shell == "" {
		if _, err := exec.LookPath("zsh"); err == nil {
			shell = "/bin/zsh"
		} else if _, err := exec.LookPath("bash"); err == nil {
			shell = "/bin/bash"
		} else {
			shell = "powershell.exe"
		}
	}

	cmd := exec.Command(shell, "-i")
	procutil.HideWindow(cmd)
	cmd.Dir = resolved
	cmd.Env = append(os.Environ(),
		"TERM=xterm-256color",
		"CLICOLOR=1",
		"CLICOLOR_FORCE=1",
		"PROMPT_EOL_MARK=",
		"PROMPT=%~ %# ",
		"PS1=\\w $ ",
	)

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 30, Cols: 120})
	if err == nil {
		s := &Session{
			Dir:      resolved,
			cmd:      cmd,
			ptmx:     ptmx,
			onUpdate: onUpdate,
		}
		go s.readLoop(ptmx)
		return s, nil
	}

	// Fallback for platforms where creack/pty is unsupported (e.g. Windows)
	fbCmd := exec.Command(shell)
	procutil.HideWindow(fbCmd)
	fbCmd.Dir = resolved
	stdin, err := fbCmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := fbCmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	fbCmd.Stderr = fbCmd.Stdout
	if err := fbCmd.Start(); err != nil {
		return nil, err
	}
	s := &Session{
		Dir:      resolved,
		cmd:      fbCmd,
		stdin:    stdin,
		stdout:   stdout,
		onUpdate: onUpdate,
	}
	go s.readLoop(stdout)
	return s, nil
}

func resolveDir(dir string) string {
	if dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return home
	}
	return "/"
}

func (s *Session) readLoop(r io.Reader) {
	tmp := make([]byte, 4096)
	for {
		n, err := r.Read(tmp)
		if n > 0 {
			clean := stripANSI(string(tmp[:n]))
			s.mu.Lock()
			s.buf.WriteString(clean)
			if s.buf.Len() > maxBufferBytes {
				str := s.buf.String()
				s.buf.Reset()
				s.buf.WriteString(str[len(str)-maxBufferBytes/2:])
			}
			s.mu.Unlock()
			if s.onUpdate != nil {
				s.onUpdate()
			}
		}
		if err != nil {
			if err != io.EOF {
				s.mu.Lock()
				s.buf.WriteString("\n[terminal closed]\n")
				s.closed = true
				s.mu.Unlock()
				if s.onUpdate != nil {
					s.onUpdate()
				}
			}
			return
		}
	}
}

func (s *Session) WriteCommand(line string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return io.ErrClosedPipe
	}
	if s.ptmx != nil {
		_, err := s.ptmx.Write([]byte(line + "\n"))
		return err
	}
	if s.stdin != nil {
		_, err := s.stdin.Write([]byte(line + "\n"))
		return err
	}
	return io.ErrClosedPipe
}

func (s *Session) Interrupt() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed && s.ptmx != nil {
		_, _ = s.ptmx.Write([]byte{0x03}) // Ctrl+C
	}
}

func (s *Session) Clear() {
	s.mu.Lock()
	s.buf.Reset()
	s.mu.Unlock()
	if s.onUpdate != nil {
		s.onUpdate()
	}
}

func (s *Session) Output() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

// Tail returns the last maxChars characters for 1-click "Ask Kodo to Fix".
// The result is plain text: escape sequences are removed and backspaces are
// resolved, so the payload sent to the chat never contains raw ANSI codes.
func (s *Session) Tail(maxChars int) string {
	out := strings.TrimSpace(PlainText(s.Output()))
	if len(out) <= maxChars {
		return out
	}
	return out[len(out)-maxChars:]
}

func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	if s.ptmx != nil {
		_ = s.ptmx.Close()
	}
	if s.stdin != nil {
		_ = s.stdin.Close()
	}
	if s.stdout != nil {
		_ = s.stdout.Close()
	}
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
}

// stripANSI keeps SGR color codes (\x1b[...m) for true colored GPU rendering and
// drops everything else that is not drawable: OSC titles, cursor movement,
// keypad mode switches (\x1b=, \x1b>), backspaces and carriage returns.
func stripANSI(s string) string {
	return Sanitize(s, true)
}
