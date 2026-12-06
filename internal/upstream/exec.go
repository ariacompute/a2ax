package upstream

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/ariacompute/a2ax/internal/config"
)

// ExecAdapter invokes an existing command-line agent service.
type ExecAdapter struct {
	command    []string
	promptMode string
	timeout    time.Duration
}

var _ Adapter = (*ExecAdapter)(nil)

// NewExecAdapter creates an exec upstream adapter. No shell is involved.
func NewExecAdapter(cfg config.UpstreamConfig) (*ExecAdapter, error) {
	if len(cfg.Command) == 0 {
		return nil, fmt.Errorf("upstream command must not be empty")
	}
	if cfg.PromptMode != "stdin" && cfg.PromptMode != "arg" {
		return nil, fmt.Errorf("upstream prompt mode must be stdin or arg")
	}
	return &ExecAdapter{
		command:    append([]string(nil), cfg.Command...),
		promptMode: cfg.PromptMode,
		timeout:    cfg.Timeout,
	}, nil
}

// Invoke runs the configured command with the prompt delivered via stdin or as
// one final argument.
func (a *ExecAdapter) Invoke(ctx context.Context, req Request) (Response, error) {
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()

	args := append([]string(nil), a.command[1:]...)
	if a.promptMode == "arg" {
		args = append(args, req.Prompt)
	}

	cmd := exec.CommandContext(ctx, a.command[0], args...)
	if a.promptMode == "stdin" {
		cmd.Stdin = strings.NewReader(req.Prompt)
	}

	stdout := &limitWriter{max: maxResponseBytes}
	stderr := &limitWriter{max: 4096}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Response{}, fmt.Errorf("upstream command timed out or was canceled")
		}
		return Response{}, fmt.Errorf("upstream command failed: %w", err)
	}
	if stdout.exceeded {
		return Response{}, fmt.Errorf("upstream response exceeds %d bytes", maxResponseBytes)
	}

	return Response{Text: strings.TrimSpace(stdout.buf.String())}, nil
}

type limitWriter struct {
	buf      bytes.Buffer
	max      int
	exceeded bool
}

func (w *limitWriter) Write(p []byte) (int, error) {
	remaining := w.max - w.buf.Len()
	if remaining <= 0 {
		w.exceeded = true
		return len(p), nil
	}
	n := len(p)
	if n > remaining {
		n = remaining
		w.exceeded = true
	}
	_, _ = w.buf.Write(p[:n])
	return len(p), nil
}
