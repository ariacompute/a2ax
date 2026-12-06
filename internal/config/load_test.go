package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func baseYAML() string {
	return `agent:
  name: legacy-agent
  description: test description
  public_url: http://example.com
upstream:
  type: http
  url: http://upstream.test/invoke
`
}

func TestLoadAppliesDefaults(t *testing.T) {
	path := writeFile(t, "a2ax.yml", baseYAML())

	cfg, err := Load(path, "")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Agent.Name != "legacy-agent" || cfg.Agent.Version != defaultAgentVersion {
		t.Fatalf("agent = %+v", cfg.Agent)
	}
	if cfg.Server.Addr != defaultServerListen || cfg.Server.JSONRPCPath != defaultJSONRPCPath || !cfg.Server.EnableREST {
		t.Fatalf("server = %+v", cfg.Server)
	}
	if cfg.Upstream.Timeout != defaultUpstreamTimeout || cfg.Upstream.PromptMode != defaultPromptMode {
		t.Fatalf("upstream = %+v", cfg.Upstream)
	}
	if len(cfg.Agent.Skills) != 1 || cfg.Agent.Skills[0].ID != "chat" {
		t.Fatalf("skills = %+v", cfg.Agent.Skills)
	}
}

func TestLoadResolvesTokenEnv(t *testing.T) {
	yamlPath := writeFile(t, "a2ax.yml", `agent:
  name: legacy-agent
  description: test
  public_url: http://example.com
server:
  auth:
    scheme: bearer
    token_env: A2AX_TEST_INBOUND
upstream:
  type: http
  url: http://upstream.test/invoke
  auth:
    scheme: bearer
    token_env: A2AX_TEST_UPSTREAM
`)
	envPath := writeFile(t, ".env", "A2AX_TEST_INBOUND=file-inbound\nA2AX_TEST_UPSTREAM=file-upstream\n")

	cfg, err := Load(yamlPath, envPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.InboundToken != "file-inbound" || cfg.Upstream.Token != "file-upstream" {
		t.Fatalf("tokens = %q / %q", cfg.Server.InboundToken, cfg.Upstream.Token)
	}

	t.Setenv("A2AX_TEST_INBOUND", "process-inbound")
	cfg, err = Load(yamlPath, envPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.InboundToken != "process-inbound" {
		t.Fatalf("inbound token = %q", cfg.Server.InboundToken)
	}
}

func TestLoadExecDefaults(t *testing.T) {
	path := writeFile(t, "a2ax.yml", `agent:
  name: legacy-agent
  description: test
  public_url: http://example.com
upstream:
  type: exec
  command: ["./agent.sh"]
  timeout: 2s
`)
	cfg, err := Load(path, "")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Upstream.PromptMode != "stdin" || cfg.Upstream.Timeout != 2*time.Second {
		t.Fatalf("upstream = %+v", cfg.Upstream)
	}
	if len(cfg.Upstream.Command) != 1 || cfg.Upstream.Command[0] != "./agent.sh" {
		t.Fatalf("command = %+v", cfg.Upstream.Command)
	}
}

func TestDecodeRejectsUnknownFields(t *testing.T) {
	yaml := strings.Replace(baseYAML(), "  name: legacy-agent\n", "  name: legacy-agent\n  extra: nope\n", 1)
	_, err := Decode(strings.NewReader(yaml))
	if err == nil || !strings.Contains(err.Error(), "extra") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoadValidation(t *testing.T) {
	tests := []struct {
		name   string
		yaml   string
		env    string
		want   string
		secret string
	}{
		{
			name: "missing agent name",
			yaml: strings.Replace(baseYAML(), "  name: legacy-agent\n", "", 1),
			want: "agent.name must not be empty",
		},
		{
			name: "invalid public URL",
			yaml: strings.Replace(baseYAML(), "http://example.com", "not-a-url", 1),
			want: "agent.public_url must be an absolute http(s) URL",
		},
		{
			name: "unknown upstream type",
			yaml: strings.Replace(baseYAML(), "type: http", "type: other", 1),
			want: "upstream.type must be http or exec",
		},
		{
			name:   "invalid prompt mode",
			yaml:   baseYAML() + "  prompt_mode: bogus\n",
			want:   "upstream.prompt_mode must be stdin or arg",
			secret: "supersecret",
		},
		{
			name: "invalid exec command",
			yaml: `agent:
  name: legacy-agent
  description: test
  public_url: http://example.com
upstream:
  type: exec
  command: []
`,
			want: "upstream.command must not be empty",
		},
		{
			name: "missing bearer token value",
			yaml: baseYAML() + "server:\n  auth: {scheme: bearer, token_env: A2AX_TEST_MISSING}\n",
			want: "A2AX_TEST_MISSING",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_ = os.Unsetenv("A2AX_TEST_MISSING")
			yamlPath := writeFile(t, "a2ax.yml", tt.yaml)
			envPath := writeFile(t, ".env", "A2AX_TEST_UPSTREAM="+tt.secret+"\n")
			_, err := Load(yamlPath, envPath)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want %q", err, tt.want)
			}
			if tt.secret != "" && strings.Contains(err.Error(), tt.secret) {
				t.Fatal("error leaked token")
			}
		})
	}
}
