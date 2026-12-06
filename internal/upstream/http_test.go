package upstream

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ariacompute/a2ax/internal/config"
)

func httpConfig(url, token string, timeout time.Duration) config.UpstreamConfig {
	return config.UpstreamConfig{Type: "http", URL: url, Token: token, Timeout: timeout}
}

func TestHTTPAdapterJSONRequestAndResponse(t *testing.T) {
	var gotAuthorization string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		gotAuthorization = req.Header.Get("Authorization")
		body, err := io.ReadAll(req.Body)
		if err != nil {
			t.Error(err)
		}
		if err := json.Unmarshal(body, &gotBody); err != nil {
			t.Error(err)
		}
		rw.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(rw, `{"text":"answer","metadata":{"source":"mock"}}`)
	}))
	defer server.Close()

	adapter, err := NewHTTPAdapter(httpConfig(server.URL, "secret-token", time.Second))
	if err != nil {
		t.Fatal(err)
	}
	response, err := adapter.Invoke(context.Background(), Request{Prompt: "hello", ContextID: "ctx", TaskID: "task"})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if response.Text != "answer" || response.Metadata["source"] != "mock" {
		t.Fatalf("response = %+v", response)
	}
	if gotAuthorization != "Bearer secret-token" {
		t.Fatalf("authorization = %q", gotAuthorization)
	}
	if gotBody["prompt"] != "hello" || gotBody["contextId"] != "ctx" || gotBody["taskId"] != "task" {
		t.Fatalf("body = %+v", gotBody)
	}
}

func TestHTTPAdapterPlainTextAndEmptyToken(t *testing.T) {
	var gotAuthorization string
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		gotAuthorization = req.Header.Get("Authorization")
		rw.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(rw, "plain answer")
	}))
	defer server.Close()

	adapter, err := NewHTTPAdapter(httpConfig(server.URL, "", time.Second))
	if err != nil {
		t.Fatal(err)
	}
	response, err := adapter.Invoke(context.Background(), Request{Prompt: "hello"})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if response.Text != "plain answer" {
		t.Fatalf("text = %q", response.Text)
	}
	if gotAuthorization != "" {
		t.Fatalf("unexpected authorization header %q", gotAuthorization)
	}
}

func TestHTTPAdapterRejectsNonSuccessWithoutLeakingToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	adapter, err := NewHTTPAdapter(httpConfig(server.URL, "secret-token", time.Second))
	if err != nil {
		t.Fatal(err)
	}
	_, err = adapter.Invoke(context.Background(), Request{Prompt: "hello"})
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("error = %v", err)
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Fatal("error leaked token")
	}
}

func TestHTTPAdapterRejectsCrossHostRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/start" {
			http.Redirect(rw, req, "http://127.0.0.1:1/other", http.StatusFound)
			return
		}
		rw.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	adapter, err := NewHTTPAdapter(httpConfig(server.URL+"/start", "", time.Second))
	if err != nil {
		t.Fatal(err)
	}
	_, err = adapter.Invoke(context.Background(), Request{Prompt: "hello"})
	if err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("error = %v", err)
	}
}

func TestHTTPAdapterResponseLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(rw, strings.Repeat("x", maxResponseBytes+10))
	}))
	defer server.Close()

	adapter, err := NewHTTPAdapter(httpConfig(server.URL, "", time.Second))
	if err != nil {
		t.Fatal(err)
	}
	_, err = adapter.Invoke(context.Background(), Request{Prompt: "hello"})
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("error = %v", err)
	}
}

func TestHTTPAdapterTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
		rw.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	adapter, err := NewHTTPAdapter(httpConfig(server.URL, "", 20*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	_, err = adapter.Invoke(context.Background(), Request{Prompt: "hello"})
	if err == nil || !strings.Contains(err.Error(), "call upstream") {
		t.Fatalf("error = %v", err)
	}
}
