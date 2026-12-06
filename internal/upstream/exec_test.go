package upstream

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ariacompute/a2ax/internal/config"
)

func execConfig(command []string, mode string, timeout time.Duration) config.UpstreamConfig {
	return config.UpstreamConfig{Type: "exec", Command: command, PromptMode: mode, Timeout: timeout}
}

func TestExecAdapterStdin(t *testing.T) {
	adapter, err := NewExecAdapter(execConfig([]string{"sh", "-c", "cat"}, "stdin", time.Second))
	if err != nil {
		t.Fatal(err)
	}
	response, err := adapter.Invoke(context.Background(), Request{Prompt: "hello stdin"})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if response.Text != "hello stdin" {
		t.Fatalf("text = %q", response.Text)
	}
}

func TestExecAdapterArg(t *testing.T) {
	adapter, err := NewExecAdapter(execConfig([]string{"sh", "-c", `printf '%s' "$1"`, "sh"}, "arg", time.Second))
	if err != nil {
		t.Fatal(err)
	}
	response, err := adapter.Invoke(context.Background(), Request{Prompt: "hello arg"})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if response.Text != "hello arg" {
		t.Fatalf("text = %q", response.Text)
	}
}

func TestExecAdapterDoesNotInvokeShellFromPrompt(t *testing.T) {
	pwned := filepath.Join(t.TempDir(), "pwned")
	prompt := `"; touch ` + pwned + `; echo "literal`
	adapter, err := NewExecAdapter(execConfig([]string{"sh", "-c", `printf '%s' "$1"`, "sh"}, "arg", time.Second))
	if err != nil {
		t.Fatal(err)
	}
	response, err := adapter.Invoke(context.Background(), Request{Prompt: prompt})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if response.Text != prompt {
		t.Fatalf("text = %q", response.Text)
	}
	if _, err := os.Stat(pwned); !os.IsNotExist(err) {
		t.Fatalf("prompt was interpreted by a shell")
	}
}

func TestExecAdapterFailureModes(t *testing.T) {
	tests := []struct {
		name    string
		command []string
		timeout time.Duration
		want    string
	}{
		{
			name:    "timeout",
			command: []string{"sh", "-c", "sleep 2"},
			timeout: 50 * time.Millisecond,
			want:    "timed out or was canceled",
		},
		{
			name:    "nonzero exit",
			command: []string{"sh", "-c", "exit 7"},
			timeout: time.Second,
			want:    "upstream command failed",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			adapter, err := NewExecAdapter(execConfig(tt.command, "stdin", tt.timeout))
			if err != nil {
				t.Fatal(err)
			}
			_, err = adapter.Invoke(context.Background(), Request{Prompt: "hello"})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}
