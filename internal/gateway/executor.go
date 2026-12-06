package gateway

import (
	"context"
	"encoding/json"
	"iter"
	"strings"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/ariacompute/a2ax/internal/upstream"
)

// NewExecutor adapts an upstream service to the official A2A AgentExecutor API.
func NewExecutor(adapter upstream.Adapter) a2asrv.AgentExecutor {
	return a2asrv.AgentExecutorFunc(func(ctx context.Context, execCtx *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
		return func(yield func(a2a.Event, error) bool) {
			if execCtx.StoredTask == nil {
				if !yield(a2a.NewSubmittedTask(execCtx, execCtx.Message), nil) {
					return
				}
			}
			if !yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateWorking, nil), nil) {
				return
			}

			prompt, metadata := messageToRequest(execCtx)
			response, err := adapter.Invoke(ctx, upstream.Request{
				Prompt:    prompt,
				ContextID: execCtx.ContextID,
				TaskID:    string(execCtx.TaskID),
				Metadata:  metadata,
			})
			if err != nil {
				message := a2a.NewMessage(a2a.MessageRoleAgent, a2a.NewTextPart("upstream agent invocation failed"))
				yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateFailed, message), nil)
				return
			}

			text := response.Text
			if strings.TrimSpace(text) == "" {
				text = "(no output from upstream agent)"
			}
			if !yield(a2a.NewArtifactEvent(execCtx, a2a.NewTextPart(text)), nil) {
				return
			}
			yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateCompleted, nil), nil)
		}
	})
}

func messageToRequest(execCtx *a2asrv.ExecutorContext) (string, map[string]any) {
	metadata := make(map[string]any)
	for key, value := range execCtx.Metadata {
		metadata[key] = value
	}

	var prompt strings.Builder
	if execCtx.Message == nil {
		text := strings.TrimSpace(prompt.String())
		return text, nilOrMap(metadata)
	}

	for key, value := range execCtx.Message.Metadata {
		metadata[key] = value
	}
	for _, part := range execCtx.Message.Parts {
		if part == nil {
			continue
		}
		if text := strings.TrimSpace(part.Text()); text != "" {
			if prompt.Len() > 0 {
				prompt.WriteString("\n\n")
			}
			prompt.WriteString(text)
			continue
		}
		if data := part.Data(); data != nil {
			encoded, err := json.Marshal(data)
			if err != nil {
				continue
			}
			if prompt.Len() > 0 {
				prompt.WriteString("\n\n")
			}
			prompt.Write(encoded)
		}
	}

	return strings.TrimSpace(prompt.String()), nilOrMap(metadata)
}

func nilOrMap(metadata map[string]any) map[string]any {
	if len(metadata) == 0 {
		return nil
	}
	return metadata
}
