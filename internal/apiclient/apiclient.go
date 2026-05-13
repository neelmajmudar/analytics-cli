// Package apiclient wraps the oapi-codegen-generated client with env-driven
// configuration, bearer-token auth, and error → exit-code mapping.
package apiclient

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/neelmajmudar/analytics-cli/internal/cliexit"
	"github.com/neelmajmudar/analytics-cli/internal/client"
)

// Client is the typed HTTP client. All commands receive one constructed by New().
type Client struct {
	*client.ClientWithResponses
	BaseURL string
}

// New returns a configured client. baseURL falls back to http://localhost:3000
// when empty; an empty token returns a BadInput exit error so PreRunE callers
// can surface the standard hint.
func New(baseURL, token string) (*Client, error) {
	if strings.TrimSpace(token) == "" {
		return nil, cliexit.Newf(cliexit.BadInput,
			"missing API token. Set $env:ANALYTICS_API_TOKEN to the value of API_SECRET_TOKEN from the backend's .env.local")
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "http://localhost:3000"
	}
	auth := func(_ context.Context, req *http.Request) error {
		req.Header.Set("Authorization", "Bearer "+token)
		return nil
	}
	cwr, err := client.NewClientWithResponses(baseURL, client.WithRequestEditorFn(auth))
	if err != nil {
		return nil, fmt.Errorf("apiclient: construct: %w", err)
	}
	return &Client{ClientWithResponses: cwr, BaseURL: baseURL}, nil
}
