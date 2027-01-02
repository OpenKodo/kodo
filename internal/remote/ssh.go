package remote

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/OpenKodo/kodo/internal/procutil"
)

type ProbeResult struct {
	Connected bool
	LatencyMS int64
	Branch    string
	Hostname  string
	Error     string
}

func controlArgs(host string) ([]string, error) {
	host = strings.TrimSpace(host)
	if host == "" || strings.HasPrefix(host, "-") {
		return nil, fmt.Errorf("invalid SSH host %q", host)
	}
	home, _ := os.UserHomeDir()
	sockDir := filepath.Join(home, ".kodo", "ssh")
	_ = os.MkdirAll(sockDir, 0o700)
	ctrlPath := filepath.Join(sockDir, "cm-%r@%h:%p")
	return []string{
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=6",
		"-o", "ControlMaster=auto",
		"-o", "ControlPersist=600",
		"-o", "ControlPath=" + ctrlPath,
		"--",
		host,
	}, nil
}

// Run executes a command on a remote SSH host inside remoteDir using ControlMaster multiplexing.
func Run(ctx context.Context, host, remoteDir, command string) (string, error) {
	if strings.TrimSpace(remoteDir) == "" {
		remoteDir = "~"
	}
	baseArgs, err := controlArgs(host)
	if err != nil {
		return "", err
	}
	wrapped := fmt.Sprintf("cd %s && %s", shellQuoteDir(remoteDir), command)
	args := append(baseArgs, wrapped)
	cmd := exec.CommandContext(ctx, "ssh", args...)
	procutil.HideWindow(cmd)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err = cmd.Run()
	return buf.String(), err
}

// Probe verifies SSH reachability, measures round-trip latency, and reads remote git branch.
func Probe(ctx context.Context, host, remoteDir string) ProbeResult {
	start := time.Now()
	out, err := Run(ctx, host, remoteDir, "hostname && (git rev-parse --abbrev-ref HEAD 2>/dev/null || basename \"$PWD\")")
	lat := time.Since(start).Milliseconds()
	if err != nil {
		return ProbeResult{LatencyMS: lat, Error: strings.TrimSpace(out + " " + err.Error())}
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	res := ProbeResult{Connected: true, LatencyMS: lat}
	if len(lines) >= 1 {
		res.Hostname = strings.TrimSpace(lines[0])
	}
	if len(lines) >= 2 {
		res.Branch = strings.TrimSpace(lines[1])
	}
	return res
}

// ExecuteTool runs Kodo's core tools transparently over SSH on a remote workspace.
func ExecuteTool(ctx context.Context, host, remoteDir, name string, args map[string]any) (string, error) {
	str := func(k, def string) string {
		if v, ok := args[k].(string); ok && v != "" {
			return v
		}
		return def
	}
	switch name {
	case "list_files":
		rel := str("path", ".")
		return Run(ctx, host, remoteDir, fmt.Sprintf("ls -1a -- %s | head -n 120", shellQuote(rel)))
	case "read_file":
		rel := str("path", "")
		start, end := 1, 250
		if v, ok := args["start_line"].(float64); ok && int(v) > 0 {
			start = int(v)
		}
		if v, ok := args["end_line"].(float64); ok && int(v) > 0 {
			end = int(v)
		}
		return Run(ctx, host, remoteDir, fmt.Sprintf("nl -ba -- %s | sed -n '%d,%dp'", shellQuote(rel), start, end))
	case "grep_search":
		q := str("query", "")
		rel := str("path", ".")
		return Run(ctx, host, remoteDir, fmt.Sprintf("(command -v rg >/dev/null && rg -n --max-count 40 -e %s -- %s || grep -rn -e %s -- %s | head -n 40)",
			shellQuote(q), shellQuote(rel), shellQuote(q), shellQuote(rel)))
	case "edit_file":
		rel := str("path", "")
		target := str("target", "")
		repl := str("replacement", "")
		t64 := base64.StdEncoding.EncodeToString([]byte(target))
		r64 := base64.StdEncoding.EncodeToString([]byte(repl))
		py := fmt.Sprintf(`python3 -c 'import base64, os, sys
p = sys.argv[1]
t = base64.b64decode(sys.argv[2]).decode()
r = base64.b64decode(sys.argv[3]).decode()
if not os.path.exists(p):
    if t != "":
        raise FileNotFoundError(p)
    d = os.path.dirname(p)
    if d:
        os.makedirs(d, exist_ok=True)
    with open(p, "w") as f:
        f.write(r)
    print("created", p)
else:
    with open(p, "r") as f:
        s = f.read()
    if t == "" or t not in s:
        raise ValueError("target not found")
    with open(p, "w") as f:
        f.write(s.replace(t, r, 1))
    print("edited", p)' %s %s %s`,
			shellQuote(rel), shellQuote(t64), shellQuote(r64))
		return Run(ctx, host, remoteDir, py)
	case "run_shell":
		return Run(ctx, host, remoteDir, str("command", ""))
	default:
		return "", fmt.Errorf("unsupported remote tool: %s", name)
	}
}

func shellQuoteDir(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" || dir == "~" {
		return `"$HOME"`
	}
	if strings.HasPrefix(dir, "~/") {
		return `"$HOME"/` + shellQuote(strings.TrimPrefix(dir, "~/"))
	}
	return shellQuote(dir)
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
