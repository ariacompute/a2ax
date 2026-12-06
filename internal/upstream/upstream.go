package upstream

import "context"

const maxResponseBytes = 1 << 20

// Request is the JSON body sent to an HTTP upstream or converted into stdin/args
// for an exec upstream.
type Request struct {
	Prompt    string         `json:"prompt"`
	ContextID string         `json:"contextId,omitempty"`
	TaskID    string         `json:"taskId,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
}

// Response is the normalized result returned by an upstream adapter.
type Response struct {
	Text     string         `json:"text"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

// Adapter invokes an existing agent service that knows nothing about A2A.
type Adapter interface {
	Invoke(context.Context, Request) (Response, error)
}
