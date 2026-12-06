// Package a2ax exposes an existing HTTP or command-line agent service as an
// A2A v1.0 agent using the official a2a-go SDK.
package a2ax

import (
	"context"
	"net/http"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/ariacompute/a2ax/internal/config"
	"github.com/ariacompute/a2ax/internal/gateway"
	"github.com/ariacompute/a2ax/internal/upstream"
)

type Config = config.Config
type AgentConfig = config.AgentConfig
type SkillConfig = config.SkillConfig
type ServerConfig = config.ServerConfig
type UpstreamConfig = config.UpstreamConfig

type UpstreamRequest = upstream.Request
type UpstreamResponse = upstream.Response
type Upstream = upstream.Adapter

// LoadConfig reads declarative settings from configPath and resolves
// token_env references from the process environment, using envFile as a
// fallback when it is not empty.
func LoadConfig(configPath, envFile string) (Config, error) {
	return config.Load(configPath, envFile)
}

// NewUpstream builds the configured upstream adapter.
func NewUpstream(cfg UpstreamConfig) (Upstream, error) {
	return upstream.New(cfg)
}

// Gateway serves A2A v1.0 for one upstream agent service.
type Gateway struct {
	server *gateway.Server
}

// NewGateway builds a gateway from a resolved configuration.
func NewGateway(cfg Config) (*Gateway, error) {
	server, err := gateway.NewServer(cfg)
	if err != nil {
		return nil, err
	}
	return &Gateway{server: server}, nil
}

// Handler returns the root HTTP handler, including Agent Card, JSON-RPC, and
// optional REST endpoints.
func (g *Gateway) Handler() http.Handler {
	return g.server.Handler()
}

// AgentCard returns the public A2A Agent Card.
func (g *Gateway) AgentCard() *a2a.AgentCard {
	return g.server.AgentCard()
}

// CallUpstream invokes the configured upstream service directly, bypassing the
// A2A protocol. It is useful for CLI diagnostics.
func CallUpstream(ctx context.Context, adapter Upstream, req UpstreamRequest) (UpstreamResponse, error) {
	return adapter.Invoke(ctx, req)
}
