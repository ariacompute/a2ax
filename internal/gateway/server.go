package gateway

import (
	"net/http"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/ariacompute/a2ax/internal/config"
	"github.com/ariacompute/a2ax/internal/upstream"
)

// Server owns the A2A protocol handlers for the gateway.
type Server struct {
	handler http.Handler
	card    *a2a.AgentCard
}

// NewServer assembles the JSON-RPC, REST, and Agent Card handlers.
func NewServer(cfg config.Config) (*Server, error) {
	adapter, err := upstream.New(cfg.Upstream)
	if err != nil {
		return nil, err
	}
	return newServer(cfg, adapter)
}

func newServer(cfg config.Config, adapter upstream.Adapter) (*Server, error) {
	card, err := NewAgentCard(cfg)
	if err != nil {
		return nil, err
	}

	handler := a2asrv.NewHandler(
		NewExecutor(adapter),
		a2asrv.WithAgentInactivityTimeout(cfg.Upstream.Timeout+5*time.Second),
	)

	mux := http.NewServeMux()
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(card))
	mux.Handle(cfg.Server.JSONRPCPath, a2asrv.NewJSONRPCHandler(handler))
	if cfg.Server.EnableREST {
		mux.Handle("/", a2asrv.NewRESTHandler(handler))
	}

	var root http.Handler = mux
	if cfg.Server.InboundToken != "" {
		root = authMiddleware(cfg.Server.InboundToken, root)
	}

	return &Server{handler: root, card: card}, nil
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.handler
}

// AgentCard returns the public card served by the gateway.
func (s *Server) AgentCard() *a2a.AgentCard {
	return s.card
}
