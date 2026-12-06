// Package config loads the declarative a2ax.yml description and resolves
// credential values named by token_env from .env or the process environment.
package config

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

const (
	defaultAgentVersion    = "dev"
	defaultServerListen    = "127.0.0.1:8080"
	defaultJSONRPCPath     = "/a2a"
	defaultUpstreamTimeout = 30 * time.Second
	defaultPromptMode      = "stdin"

	schemeNone   = "none"
	schemeBearer = "bearer"
)

var envNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Config is the fully resolved runtime configuration.
type Config struct {
	Agent    AgentConfig
	Server   ServerConfig
	Upstream UpstreamConfig
}

// AgentConfig describes the public A2A Agent Card.
type AgentConfig struct {
	Name        string
	Description string
	Version     string
	PublicURL   string
	Skills      []SkillConfig
}

// SkillConfig describes one advertised A2A skill.
type SkillConfig struct {
	ID          string
	Name        string
	Description string
	Examples    []string
	InputModes  []string
	OutputModes []string
	Tags        []string
}

// ServerConfig describes the gateway HTTP server and inbound authentication.
type ServerConfig struct {
	Addr         string
	JSONRPCPath  string
	EnableREST   bool
	InboundToken string
}

// UpstreamConfig describes the existing agent service behind the gateway.
type UpstreamConfig struct {
	Type       string
	URL        string
	Token      string
	Timeout    time.Duration
	Command    []string
	PromptMode string
}

type fileConfig struct {
	Agent    fileAgent    `yaml:"agent"`
	Server   fileServer   `yaml:"server"`
	Upstream fileUpstream `yaml:"upstream"`
}

type fileAgent struct {
	Name        string      `yaml:"name"`
	Description string      `yaml:"description"`
	Version     string      `yaml:"version"`
	PublicURL   string      `yaml:"public_url"`
	Skills      []fileSkill `yaml:"skills"`
}

type fileSkill struct {
	ID          string   `yaml:"id"`
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Examples    []string `yaml:"examples"`
	InputModes  []string `yaml:"input_modes"`
	OutputModes []string `yaml:"output_modes"`
	Tags        []string `yaml:"tags"`
}

type fileServer struct {
	Listen      string    `yaml:"listen"`
	JSONRPCPath string    `yaml:"jsonrpc_path"`
	EnableREST  *bool     `yaml:"enable_rest"`
	Auth        *fileAuth `yaml:"auth"`
}

type fileUpstream struct {
	Type       string    `yaml:"type"`
	URL        string    `yaml:"url"`
	Command    []string  `yaml:"command"`
	PromptMode string    `yaml:"prompt_mode"`
	Timeout    duration  `yaml:"timeout"`
	Auth       *fileAuth `yaml:"auth"`
}

type fileAuth struct {
	Scheme   string `yaml:"scheme"`
	TokenEnv string `yaml:"token_env"`
}

type duration time.Duration

// UnmarshalYAML accepts the "30s" form and rejects bare integers, which are
// almost always a unit mistake.
func (d *duration) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.ScalarNode {
		return fmt.Errorf("duration must be a scalar like \"30s\"")
	}
	parsed, err := time.ParseDuration(strings.TrimSpace(value.Value))
	if err != nil {
		return fmt.Errorf("invalid duration %q", value.Value)
	}
	*d = duration(parsed)
	return nil
}

// Load reads a2ax.yml, applies defaults, validates it, and resolves token_env
// references from the process environment first and envFile second.
func Load(configPath, envFile string) (Config, error) {
	if strings.TrimSpace(configPath) == "" {
		return Config{}, fmt.Errorf("config: path is required")
	}
	file, err := os.Open(configPath)
	if err != nil {
		return Config{}, fmt.Errorf("config: %s: %w", configPath, err)
	}
	defer func() { _ = file.Close() }()

	raw, err := Decode(file)
	if err != nil {
		return Config{}, fmt.Errorf("config: %s: %w", configPath, err)
	}
	values, err := readEnvFile(envFile)
	if err != nil {
		return Config{}, err
	}
	return raw.resolve(func(key string) string {
		if value, ok := os.LookupEnv(key); ok {
			return value
		}
		return values[key]
	})
}

// Decode parses YAML (or JSON, because YAML is a superset) with unknown keys
// rejected. A typo must not silently produce a permissive gateway.
func Decode(r io.Reader) (*fileConfig, error) {
	decoder := yaml.NewDecoder(r)
	decoder.KnownFields(true)
	raw := &fileConfig{}
	if err := decoder.Decode(raw); err != nil {
		if err == io.EOF {
			return nil, fmt.Errorf("config: file is empty")
		}
		return nil, fmt.Errorf("config: decode: %w", err)
	}
	raw.applyDefaults()
	if err := raw.validate(); err != nil {
		return nil, err
	}
	return raw, nil
}

func readEnvFile(envFile string) (map[string]string, error) {
	if strings.TrimSpace(envFile) == "" {
		return map[string]string{}, nil
	}
	values, err := godotenv.Read(envFile)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, fmt.Errorf("config: env file %s: %w", envFile, err)
	}
	return values, nil
}

func (f *fileConfig) applyDefaults() {
	f.Agent.Name = strings.TrimSpace(f.Agent.Name)
	f.Agent.Description = strings.TrimSpace(f.Agent.Description)
	f.Agent.PublicURL = strings.TrimSpace(f.Agent.PublicURL)
	if f.Agent.Version == "" {
		f.Agent.Version = defaultAgentVersion
	}
	if len(f.Agent.Skills) == 0 {
		f.Agent.Skills = []fileSkill{{
			ID:          "chat",
			Name:        "Chat",
			Description: "Answer using the existing agent service",
			Tags:        []string{"chat"},
		}}
	}
	for i := range f.Agent.Skills {
		skill := &f.Agent.Skills[i]
		skill.ID = strings.TrimSpace(skill.ID)
		skill.Name = strings.TrimSpace(skill.Name)
		skill.Description = strings.TrimSpace(skill.Description)
		if len(skill.Tags) == 0 {
			skill.Tags = []string{"general"}
		}
	}

	f.Server.Listen = strings.TrimSpace(f.Server.Listen)
	if f.Server.Listen == "" {
		f.Server.Listen = defaultServerListen
	}
	f.Server.JSONRPCPath = strings.TrimSpace(f.Server.JSONRPCPath)
	if f.Server.JSONRPCPath == "" {
		f.Server.JSONRPCPath = defaultJSONRPCPath
	}
	if f.Server.EnableREST == nil {
		enabled := true
		f.Server.EnableREST = &enabled
	}
	if f.Server.Auth == nil {
		f.Server.Auth = &fileAuth{Scheme: schemeNone}
	}
	if f.Server.Auth.Scheme == "" {
		f.Server.Auth.Scheme = schemeNone
	}

	f.Upstream.Type = strings.TrimSpace(f.Upstream.Type)
	f.Upstream.URL = strings.TrimSpace(f.Upstream.URL)
	f.Upstream.PromptMode = strings.TrimSpace(f.Upstream.PromptMode)
	if f.Upstream.PromptMode == "" {
		f.Upstream.PromptMode = defaultPromptMode
	}
	if f.Upstream.Timeout <= 0 {
		f.Upstream.Timeout = duration(defaultUpstreamTimeout)
	}
	if f.Upstream.Auth == nil {
		f.Upstream.Auth = &fileAuth{Scheme: schemeNone}
	}
	if f.Upstream.Auth.Scheme == "" {
		f.Upstream.Auth.Scheme = schemeNone
	}
}

func (f *fileConfig) validate() error {
	if f.Agent.Name == "" {
		return fmt.Errorf("agent.name must not be empty")
	}
	if f.Agent.Description == "" {
		return fmt.Errorf("agent.description must not be empty")
	}
	if err := validateHTTPURL("agent.public_url", f.Agent.PublicURL); err != nil {
		return err
	}
	for i, skill := range f.Agent.Skills {
		where := fmt.Sprintf("agent.skills[%d]", i)
		if skill.ID == "" || skill.Name == "" || skill.Description == "" {
			return fmt.Errorf("%s needs id, name and description", where)
		}
	}

	if f.Server.Listen == "" {
		return fmt.Errorf("server.listen must not be empty")
	}
	if !strings.HasPrefix(f.Server.JSONRPCPath, "/") || f.Server.JSONRPCPath == "/" {
		return fmt.Errorf("server.jsonrpc_path must be an absolute path other than /")
	}
	if err := validateAuth("server.auth", f.Server.Auth); err != nil {
		return err
	}

	if f.Upstream.Type != "http" && f.Upstream.Type != "exec" {
		return fmt.Errorf("upstream.type must be http or exec")
	}
	if time.Duration(f.Upstream.Timeout) <= 0 {
		return fmt.Errorf("upstream.timeout must be positive")
	}
	if f.Upstream.PromptMode != "stdin" && f.Upstream.PromptMode != "arg" {
		return fmt.Errorf("upstream.prompt_mode must be stdin or arg")
	}
	if err := validateAuth("upstream.auth", f.Upstream.Auth); err != nil {
		return err
	}

	switch f.Upstream.Type {
	case "http":
		if err := validateHTTPURL("upstream.url", f.Upstream.URL); err != nil {
			return err
		}
	case "exec":
		if len(f.Upstream.Command) == 0 {
			return fmt.Errorf("upstream.command must not be empty")
		}
		for _, part := range f.Upstream.Command {
			if part == "" {
				return fmt.Errorf("upstream.command must not contain empty values")
			}
		}
	}
	return nil
}

func (f *fileConfig) resolve(get func(string) string) (Config, error) {
	inboundToken, err := resolveToken("server.auth", f.Server.Auth, get)
	if err != nil {
		return Config{}, err
	}
	upstreamToken, err := resolveToken("upstream.auth", f.Upstream.Auth, get)
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		Agent: AgentConfig{
			Name:        f.Agent.Name,
			Description: f.Agent.Description,
			Version:     f.Agent.Version,
			PublicURL:   f.Agent.PublicURL,
			Skills:      make([]SkillConfig, 0, len(f.Agent.Skills)),
		},
		Server: ServerConfig{
			Addr:         f.Server.Listen,
			JSONRPCPath:  f.Server.JSONRPCPath,
			EnableREST:   f.Server.EnableREST != nil && *f.Server.EnableREST,
			InboundToken: inboundToken,
		},
		Upstream: UpstreamConfig{
			Type:       f.Upstream.Type,
			URL:        f.Upstream.URL,
			Token:      upstreamToken,
			Timeout:    time.Duration(f.Upstream.Timeout),
			Command:    append([]string(nil), f.Upstream.Command...),
			PromptMode: f.Upstream.PromptMode,
		},
	}
	for _, skill := range f.Agent.Skills {
		cfg.Agent.Skills = append(cfg.Agent.Skills, SkillConfig{
			ID:          skill.ID,
			Name:        skill.Name,
			Description: skill.Description,
			Examples:    append([]string(nil), skill.Examples...),
			InputModes:  append([]string(nil), skill.InputModes...),
			OutputModes: append([]string(nil), skill.OutputModes...),
			Tags:        append([]string(nil), skill.Tags...),
		})
	}
	return cfg, nil
}

func validateAuth(where string, auth *fileAuth) error {
	if auth == nil {
		return nil
	}
	if auth.Scheme != schemeNone && auth.Scheme != schemeBearer {
		return fmt.Errorf("%s.scheme must be none or bearer", where)
	}
	if auth.Scheme == schemeBearer && !envNameRe.MatchString(auth.TokenEnv) {
		return fmt.Errorf("%s.token_env must be a valid environment variable name", where)
	}
	return nil
}

func resolveToken(where string, auth *fileAuth, get func(string) string) (string, error) {
	if auth == nil || auth.Scheme == schemeNone {
		return "", nil
	}
	value := strings.TrimSpace(get(auth.TokenEnv))
	if value == "" {
		return "", fmt.Errorf("%s.token_env %q is empty", where, auth.TokenEnv)
	}
	return value, nil
}

func validateHTTPURL(field, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%s must be an absolute http(s) URL", field)
	}
	return nil
}
