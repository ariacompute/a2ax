package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
)

type invokeRequest struct {
	Prompt    string         `json:"prompt"`
	ContextID string         `json:"contextId"`
	TaskID    string         `json:"taskId"`
	Metadata  map[string]any `json:"metadata"`
}

func main() {
	addr := os.Getenv("MOCK_AGENT_ADDR")
	if strings.TrimSpace(addr) == "" {
		addr = ":9000"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /invoke", func(rw http.ResponseWriter, req *http.Request) {
		var body invokeRequest
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			http.Error(rw, "invalid JSON", http.StatusBadRequest)
			return
		}
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(map[string]any{
			"text":     "echo: " + body.Prompt,
			"metadata": map[string]any{"agent": "mock"},
		})
	})
	mux.HandleFunc("GET /healthz", func(rw http.ResponseWriter, _ *http.Request) {
		rw.WriteHeader(http.StatusOK)
		_, _ = rw.Write([]byte("ok\n"))
	})

	log.Printf("mock agent listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
