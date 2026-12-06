package gateway

import (
	"net/url"
	"strings"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/ariacompute/a2ax/internal/config"
)

const bearerSchemeName = a2a.SecuritySchemeName("bearer")

// NewAgentCard builds a public A2A v1.0 Agent Card from configuration.
func NewAgentCard(cfg config.Config) (*a2a.AgentCard, error) {
	jsonrpcURL, err := url.JoinPath(cfg.Agent.PublicURL, cfg.Server.JSONRPCPath)
	if err != nil {
		return nil, err
	}

	interfaces := []*a2a.AgentInterface{
		a2a.NewAgentInterface(jsonrpcURL, a2a.TransportProtocolJSONRPC),
	}
	if cfg.Server.EnableREST {
		interfaces = append(interfaces, a2a.NewAgentInterface(
			strings.TrimSuffix(cfg.Agent.PublicURL, "/"),
			a2a.TransportProtocolHTTPJSON,
		))
	}

	skills := make([]a2a.AgentSkill, 0, len(cfg.Agent.Skills))
	for _, skill := range cfg.Agent.Skills {
		skills = append(skills, a2a.AgentSkill{
			ID:          skill.ID,
			Name:        skill.Name,
			Description: skill.Description,
			Examples:    skill.Examples,
			InputModes:  skill.InputModes,
			OutputModes: skill.OutputModes,
			Tags:        skill.Tags,
		})
	}

	card := &a2a.AgentCard{
		Name:                cfg.Agent.Name,
		Description:         cfg.Agent.Description,
		Version:             cfg.Agent.Version,
		SupportedInterfaces: interfaces,
		Capabilities: a2a.AgentCapabilities{
			Streaming:         true,
			PushNotifications: false,
		},
		DefaultInputModes:  []string{"text/plain", "application/json"},
		DefaultOutputModes: []string{"text/plain"},
		Skills:             skills,
	}

	if cfg.Server.InboundToken != "" {
		card.SecuritySchemes = a2a.NamedSecuritySchemes{
			bearerSchemeName: a2a.HTTPAuthSecurityScheme{Scheme: "Bearer"},
		}
		card.SecurityRequirements = a2a.SecurityRequirementsOptions{
			a2a.SecurityRequirements{bearerSchemeName: a2a.SecuritySchemeScopes{}},
		}
	}

	return card, nil
}
