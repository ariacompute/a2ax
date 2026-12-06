package a2ax

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPublicAPI(t *testing.T) {
	dir := t.TempDir()
	yamlPath := filepath.Join(dir, "a2ax.yml")
	yaml := `agent:
  name: public-agent
  description: public API test
  public_url: http://example.com
upstream:
  type: exec
  command: ["sh", "-c", "cat"]
  prompt_mode: stdin
`
	if err := os.WriteFile(yamlPath, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(yamlPath, "")
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	gateway, err := NewGateway(cfg)
	if err != nil {
		t.Fatalf("NewGateway: %v", err)
	}
	if gateway.Handler() == nil || gateway.AgentCard().Name != "public-agent" {
		t.Fatal("unexpected gateway")
	}

	adapter, err := NewUpstream(cfg.Upstream)
	if err != nil {
		t.Fatalf("NewUpstream: %v", err)
	}
	response, err := CallUpstream(context.Background(), adapter, UpstreamRequest{Prompt: "hello"})
	if err != nil {
		t.Fatalf("CallUpstream: %v", err)
	}
	if response.Text != "hello" {
		t.Fatalf("response = %q", response.Text)
	}
}
