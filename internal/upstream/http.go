package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/ariacompute/a2ax/internal/config"
)

// HTTPAdapter calls an existing HTTP agent service.
type HTTPAdapter struct {
	endpoint string
	token    string
	client   *http.Client
}

var _ Adapter = (*HTTPAdapter)(nil)

// NewHTTPAdapter creates an HTTP upstream adapter.
func NewHTTPAdapter(cfg config.UpstreamConfig) (*HTTPAdapter, error) {
	u, err := url.Parse(cfg.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("upstream URL must be an absolute http(s) URL")
	}

	client := &http.Client{
		Timeout: cfg.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("too many upstream redirects")
			}
			if req.URL.Host != u.Host {
				return fmt.Errorf("upstream redirect to a different host is not allowed")
			}
			return nil
		},
	}

	return &HTTPAdapter{endpoint: cfg.URL, token: cfg.Token, client: client}, nil
}

// Invoke sends a normalized request to the configured HTTP service.
func (a *HTTPAdapter) Invoke(ctx context.Context, req Request) (Response, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return Response{}, fmt.Errorf("encode upstream request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.endpoint, bytes.NewReader(body))
	if err != nil {
		return Response{}, fmt.Errorf("create upstream request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if a.token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+a.token)
	}

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return Response{}, fmt.Errorf("call upstream: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return Response{}, fmt.Errorf("upstream returned HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return Response{}, fmt.Errorf("read upstream response: %w", err)
	}
	if len(data) > maxResponseBytes {
		return Response{}, fmt.Errorf("upstream response exceeds %d bytes", maxResponseBytes)
	}

	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "json") {
		var parsed struct {
			Text  string `json:"text"`
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
			Metadata map[string]any `json:"metadata"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			return Response{}, fmt.Errorf("upstream returned invalid JSON")
		}
		if parsed.Text == "" && len(parsed.Parts) > 0 {
			texts := make([]string, 0, len(parsed.Parts))
			for _, part := range parsed.Parts {
				if part.Text != "" {
					texts = append(texts, part.Text)
				}
			}
			parsed.Text = strings.Join(texts, "\n")
		}
		return Response{Text: strings.TrimSpace(parsed.Text), Metadata: parsed.Metadata}, nil
	}

	return Response{Text: strings.TrimSpace(string(data))}, nil
}
