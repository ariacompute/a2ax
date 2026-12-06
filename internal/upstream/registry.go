package upstream

import (
	"fmt"

	"github.com/ariacompute/a2ax/internal/config"
)

// New builds the adapter selected by A2AX_UPSTREAM_TYPE.
func New(cfg config.UpstreamConfig) (Adapter, error) {
	switch cfg.Type {
	case "http":
		return NewHTTPAdapter(cfg)
	case "exec":
		return NewExecAdapter(cfg)
	default:
		return nil, fmt.Errorf("unknown upstream type")
	}
}
