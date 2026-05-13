package apiclient

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"

	"github.com/neelmajmudar/analytics-cli/internal/cliexit"
)

// errorBody is the standard error envelope returned by the Next.js backend.
type errorBody struct {
	Error string `json:"error"`
}

// MapStatus turns an HTTP status code + raw response body into a typed
// exit error. Used after every WithResponse-style call to inspect the
// HTTPResponse + Body fields the generated client surfaces.
//
// Statuses 200–299 return nil; otherwise the code maps to:
//
//	401, 403 → cliexit.Auth (4)
//	404      → cliexit.NotFound (5)
//	5xx      → cliexit.Backend (3)
//	other    → cliexit.Backend (3)  (treat unexpected 4xx as backend issue
//	                                  rather than user error — usage errors
//	                                  are caught client-side as BadInput)
func MapStatus(status int, body []byte) error {
	if status >= 200 && status < 300 {
		return nil
	}
	msg := decodeBody(body)
	switch {
	case status == 401 || status == 403:
		return cliexit.New(cliexit.Auth, fmt.Errorf(
			"auth rejected (HTTP %d): %s. Verify $env:ANALYTICS_API_TOKEN matches the server's API_SECRET_TOKEN", status, msg))
	case status == 404:
		return cliexit.New(cliexit.NotFound, fmt.Errorf("not found (HTTP %d): %s", status, msg))
	case status == 400:
		// Server-side validation failure usually reflects a bad CLI flag combo.
		return cliexit.New(cliexit.BadInput, fmt.Errorf("bad request (HTTP %d): %s", status, msg))
	case status >= 500:
		return cliexit.New(cliexit.Backend, fmt.Errorf("backend error (HTTP %d): %s", status, msg))
	default:
		return cliexit.New(cliexit.Backend, fmt.Errorf("unexpected HTTP %d: %s", status, msg))
	}
}

// MapTransport classifies a transport-level error (no HTTP response at all)
// as cliexit.Network. Pass through nil unchanged.
func MapTransport(err error) error {
	if err == nil {
		return nil
	}
	// Already a typed cliexit error — propagate.
	var ce *cliexit.Error
	if errors.As(err, &ce) {
		return err
	}
	// net.OpError, *url.Error wrapping dial errors, etc.
	var netErr net.Error
	var urlErr *url.Error
	if errors.As(err, &netErr) || errors.As(err, &urlErr) {
		return cliexit.New(cliexit.Network, fmt.Errorf(
			"cannot reach backend at the configured base URL: %w. Is the dev server running?", err))
	}
	return cliexit.New(cliexit.Network, err)
}

func decodeBody(body []byte) string {
	if len(body) == 0 {
		return "(no body)"
	}
	var eb errorBody
	if err := json.Unmarshal(body, &eb); err == nil && eb.Error != "" {
		return eb.Error
	}
	// Truncate large blobs.
	if len(body) > 400 {
		return string(body[:400]) + "…(truncated)"
	}
	return string(body)
}
