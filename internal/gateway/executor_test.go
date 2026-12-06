package gateway

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/ariacompute/a2ax/internal/upstream"
)

type stubAdapter struct {
	response upstream.Response
	err      error
	got      upstream.Request
}

func (s *stubAdapter) Invoke(_ context.Context, req upstream.Request) (upstream.Response, error) {
	s.got = req
	return s.response, s.err
}

func testExecutorContext() *a2asrv.ExecutorContext {
	return &a2asrv.ExecutorContext{
		TaskID:    a2a.NewTaskID(),
		ContextID: "test-context",
		Message: a2a.NewMessage(
			a2a.MessageRoleUser,
			a2a.NewTextPart("hello"),
			a2a.NewDataPart(map[string]any{"kind": "test"}),
		),
	}
}

func TestExecutorEmitsSuccessEvents(t *testing.T) {
	adapter := &stubAdapter{response: upstream.Response{Text: "answer"}}
	executor := NewExecutor(adapter)

	var kinds []string
	var states []a2a.TaskState
	var artifactText strings.Builder
	for event, err := range executor.Execute(context.Background(), testExecutorContext()) {
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		switch value := event.(type) {
		case *a2a.Task:
			kinds = append(kinds, "task")
		case *a2a.TaskStatusUpdateEvent:
			kinds = append(kinds, "status")
			states = append(states, value.Status.State)
		case *a2a.TaskArtifactUpdateEvent:
			kinds = append(kinds, "artifact")
			artifactText.WriteString(value.Artifact.Parts[0].Text())
		default:
			t.Fatalf("unexpected event %T", event)
		}
	}

	wantKinds := []string{"task", "status", "artifact", "status"}
	if !reflect.DeepEqual(kinds, wantKinds) {
		t.Fatalf("kinds = %v, want %v", kinds, wantKinds)
	}
	wantStates := []a2a.TaskState{a2a.TaskStateWorking, a2a.TaskStateCompleted}
	if !reflect.DeepEqual(states, wantStates) {
		t.Fatalf("states = %v, want %v", states, wantStates)
	}
	if artifactText.String() != "answer" {
		t.Fatalf("artifact = %q", artifactText.String())
	}
	if !strings.Contains(adapter.got.Prompt, "hello") || !strings.Contains(adapter.got.Prompt, `"kind":"test"`) {
		t.Fatalf("prompt = %q", adapter.got.Prompt)
	}
	if adapter.got.ContextID != "test-context" || adapter.got.TaskID == "" {
		t.Fatalf("request ids = %+v", adapter.got)
	}
}

func TestExecutorEmitsSanitizedFailure(t *testing.T) {
	adapter := &stubAdapter{err: errors.New("upstream secret-token failure")}
	executor := NewExecutor(adapter)

	var failed *a2a.TaskStatusUpdateEvent
	for event, err := range executor.Execute(context.Background(), testExecutorContext()) {
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if status, ok := event.(*a2a.TaskStatusUpdateEvent); ok && status.Status.State == a2a.TaskStateFailed {
			failed = status
		}
	}
	if failed == nil {
		t.Fatal("missing failed status")
	}
	if failed.Status.Message == nil || failed.Status.Message.Parts[0].Text() != "upstream agent invocation failed" {
		t.Fatalf("failure message = %+v", failed.Status.Message)
	}
}

func TestExecutorCancelEmitsCanceledStatus(t *testing.T) {
	executor := NewExecutor(&stubAdapter{})
	var states []a2a.TaskState
	for event, err := range executor.Cancel(context.Background(), testExecutorContext()) {
		if err != nil {
			t.Fatalf("Cancel: %v", err)
		}
		status, ok := event.(*a2a.TaskStatusUpdateEvent)
		if !ok {
			t.Fatalf("unexpected event %T", event)
		}
		states = append(states, status.Status.State)
	}
	if !reflect.DeepEqual(states, []a2a.TaskState{a2a.TaskStateCanceled}) {
		t.Fatalf("states = %v", states)
	}
}
