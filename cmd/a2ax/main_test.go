package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestConfig(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	configPath := filepath.Join(dir, "a2ax.yml")
	envPath := filepath.Join(dir, ".env")

	yaml := `agent:
  name: cli-agent
  description: CLI test
  public_url: http://example.com
upstream:
  type: exec
  command: ["sh", "-c", "cat"]
  prompt_mode: stdin
`
	if err := os.WriteFile(configPath, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return configPath, envPath
}

func TestCLIValidateAndInvoke(t *testing.T) {
	configPath, envPath := writeTestConfig(t)

	var validateOut, validateErr bytes.Buffer
	args := []string{"validate", "--config", configPath, "--env-file", envPath}
	if code := run(args, &validateOut, &validateErr); code != 0 {
		t.Fatalf("validate code = %d, stderr = %s", code, validateErr.String())
	}
	if !strings.Contains(validateOut.String(), "configuration OK") {
		t.Fatalf("validate output = %s", validateOut.String())
	}

	var invokeOut, invokeErr bytes.Buffer
	args = []string{"invoke", "--config", configPath, "--env-file", envPath, "--text", "hello cli"}
	if code := run(args, &invokeOut, &invokeErr); code != 0 {
		t.Fatalf("invoke code = %d, stderr = %s", code, invokeErr.String())
	}
	if strings.TrimSpace(invokeOut.String()) != "hello cli" {
		t.Fatalf("invoke output = %s", invokeOut.String())
	}
}

func TestCLIUnknownCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"unknown"}, &out, &errOut); code != 2 {
		t.Fatalf("code = %d", code)
	}
}
