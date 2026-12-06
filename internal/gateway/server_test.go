package gateway

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/ariacompute/a2ax/internal/config"
	"github.com/ariacompute/a2ax/internal/upstream"
)

type echoAdapter struct{}

func (echoAdapter) Invoke(_ context.Context, req upstream.Request) (upstream.Response, error) {
	return upstream.Response{Text: "echo: " + req.Prompt}, nil
}

type blockingAdapter struct {
	started chan struct{}
}

func (b *blockingAdapter) Invoke(ctx context.Context, _ upstream.Request) (upstream.Response, error) {
	close(b.started)
	<-ctx.Done()
	return upstream.Response{}, ctx.Err()
}

func testConfig(publicURL string) config.Config {
	return config.Config{
		Agent: config.AgentConfig{
			Name:        "test-agent",
			Description: "Test agent",
			Version:     "1.0.0",
			PublicURL:   publicURL,
			Skills: []config.SkillConfig{
				{ID: "chat", Name: "Chat", Description: "Chat", Tags: []string{"chat"}},
			},
		},
		Server: config.ServerConfig{
			Addr:        ":8080",
			JSONRPCPath: "/a2a",
			EnableREST:  true,
		},
		Upstream: config.UpstreamConfig{
			Type:    "http",
			URL:     "http://127.0.0.1:9000/invoke",
			Timeout: time.Second,
		},
	}
}

func newTestClient(t *testing.T, server *httptest.Server) *a2aclient.Client {
	t.Helper()
	client, err := a2aclient.NewFromEndpoints(context.Background(), []*a2a.AgentInterface{
		{URL: server.URL + "/a2a", ProtocolBinding: a2a.TransportProtocolJSONRPC, ProtocolVersion: a2a.Version},
	})
	if err != nil {
		t.Fatalf("NewFromEndpoints: %v", err)
	}
	return client
}

func TestAgentCardIsA2AV10(t *testing.T) {
	cfg := testConfig("http://example.com")
	cfg.Server.InboundToken = "card-secret"
	gateway, err := NewServer(cfg)
	if err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, a2asrv.WellKnownAgentCardPath, nil)
	gateway.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if strings.Contains(recorder.Body.String(), "card-secret") {
		t.Fatal("card leaked token")
	}

	var card struct {
		SupportedInterfaces []struct {
			URL             string `json:"url"`
			ProtocolBinding string `json:"protocolBinding"`
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"supportedInterfaces"`
		Capabilities struct {
			Streaming         bool `json:"streaming"`
			PushNotifications bool `json:"pushNotifications"`
		} `json:"capabilities"`
		SecuritySchemes map[string]any `json:"securitySchemes"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &card); err != nil {
		t.Fatalf("decode card: %v", err)
	}
	if len(card.SupportedInterfaces) != 2 {
		t.Fatalf("interfaces = %+v", card.SupportedInterfaces)
	}
	if card.SupportedInterfaces[0].ProtocolBinding != string(a2a.TransportProtocolJSONRPC) ||
		card.SupportedInterfaces[0].ProtocolVersion != string(a2a.Version) {
		t.Fatalf("primary interface = %+v", card.SupportedInterfaces[0])
	}
	if !card.Capabilities.Streaming || card.Capabilities.PushNotifications {
		t.Fatalf("capabilities = %+v", card.Capabilities)
	}
	if _, ok := card.SecuritySchemes["bearer"]; !ok {
		t.Fatalf("security schemes = %+v", card.SecuritySchemes)
	}
}

func TestJSONRPCSendMessageThroughOfficialClient(t *testing.T) {
	cfg := testConfig("http://example.com")
	gateway, err := newServer(cfg, echoAdapter{})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(gateway.Handler())
	defer server.Close()

	client := newTestClient(t, server)
	result, err := client.SendMessage(context.Background(), &a2a.SendMessageRequest{
		Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart("hello")),
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	task, ok := result.(*a2a.Task)
	if !ok {
		t.Fatalf("result = %T", result)
	}
	if task.Status.State != a2a.TaskStateCompleted {
		t.Fatalf("state = %s", task.Status.State)
	}
	if len(task.Artifacts) == 0 || task.Artifacts[0].Parts[0].Text() != "echo: hello" {
		t.Fatalf("artifacts = %+v", task.Artifacts)
	}

	fetched, err := client.GetTask(context.Background(), &a2a.GetTaskRequest{ID: task.ID})
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if fetched.ID != task.ID {
		t.Fatalf("fetched ID = %s", fetched.ID)
	}
}

func TestJSONRPCStreamingThroughOfficialClient(t *testing.T) {
	cfg := testConfig("http://example.com")
	gateway, err := newServer(cfg, echoAdapter{})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(gateway.Handler())
	defer server.Close()

	client := newTestClient(t, server)
	var artifactSeen, completed bool
	for event, err := range client.SendStreamingMessage(context.Background(), &a2a.SendMessageRequest{
		Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart("stream")),
	}) {
		if err != nil {
			t.Fatalf("stream: %v", err)
		}
		switch value := event.(type) {
		case *a2a.TaskArtifactUpdateEvent:
			artifactSeen = true
		case *a2a.TaskStatusUpdateEvent:
			if value.Status.State == a2a.TaskStateCompleted {
				completed = true
			}
		}
	}
	if !artifactSeen || !completed {
		t.Fatalf("artifact=%v completed=%v", artifactSeen, completed)
	}
}

func TestCancelTaskThroughOfficialClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	blocking := &blockingAdapter{started: make(chan struct{})}
	cfg := testConfig("http://example.com")
	gateway, err := newServer(cfg, blocking)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(gateway.Handler())
	defer server.Close()

	client := newTestClient(t, server)
	result, err := client.SendMessage(ctx, &a2a.SendMessageRequest{
		Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart("blocking")),
		Config:  &a2a.SendMessageConfig{ReturnImmediately: true},
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	task, ok := result.(*a2a.Task)
	if !ok {
		t.Fatalf("result = %T", result)
	}
	<-blocking.started

	canceled, err := client.CancelTask(ctx, &a2a.CancelTaskRequest{ID: task.ID})
	if err != nil {
		t.Fatalf("CancelTask: %v", err)
	}
	if canceled.Status.State != a2a.TaskStateCanceled {
		t.Fatalf("state = %s", canceled.Status.State)
	}
}

func TestInboundAuthAndVersionRejection(t *testing.T) {
	cfg := testConfig("http://example.com")
	cfg.Server.InboundToken = "inbound-secret"
	gateway, err := NewServer(cfg)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(gateway.Handler())
	defer server.Close()

	payload := `{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"messageId":"m1","role":"ROLE_USER","parts":[{"text":"hi"}]}}}`

	unauthorized, err := http.Post(server.URL+"/a2a", "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer unauthorized.Body.Close()
	if unauthorized.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d", unauthorized.StatusCode)
	}

	req, err := http.NewRequest(http.MethodPost, server.URL+"/a2a", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer inbound-secret")
	authorized, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer authorized.Body.Close()
	if authorized.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", authorized.StatusCode)
	}

	versionReq, err := http.NewRequest(http.MethodPost, server.URL+"/a2a", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	versionReq.Header.Set("Content-Type", "application/json")
	versionReq.Header.Set("Authorization", "Bearer inbound-secret")
	versionReq.Header.Set("A2A-Version", "0.3")
	oldVersion, err := http.DefaultClient.Do(versionReq)
	if err != nil {
		t.Fatal(err)
	}
	defer oldVersion.Body.Close()
	body, err := io.ReadAll(oldVersion.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "VERSION_NOT_SUPPORTED") && !strings.Contains(string(body), "-32009") {
		t.Fatalf("version response = %s", body)
	}
}
