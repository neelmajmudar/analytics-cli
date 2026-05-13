package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/neelmajmudar/analytics-cli/internal/apiclient"
	"github.com/neelmajmudar/analytics-cli/internal/cliexit"
	"github.com/neelmajmudar/analytics-cli/internal/render"
)

// rootCtx returns a context for an HTTP call. Today a plain context.Background;
// kept as a seam so we can add timeouts/signal handling without touching every command.
func rootCtx() context.Context { return context.Background() }

// ensureClient is sugar for `newClient()` that wraps non-cliexit construction
// errors so they surface a sensible exit code.
func ensureClient() (*apiclient.Client, error) {
	c, err := newClient()
	if err != nil {
		return nil, err // already a cliexit.Error when constructed via apiclient.New
	}
	return c, nil
}

// parseUUID parses a CLI-supplied UUID, returning a BadInput exit error on failure.
func parseUUID(raw, what string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, cliexit.Newf(cliexit.BadInput, "invalid %s %q: %v", what, raw, err)
	}
	return id, nil
}

// resolveMode picks JSON or Table based on --json and stdout TTY state.
func resolveMode() render.Mode { return render.Resolve(flagJSON, os.Stdout) }

// strOrDash extracts a string field from a map[string]any, returning "—" when
// absent or non-string.
func strOrDash(row any, key string) string {
	m, ok := row.(map[string]any)
	if !ok {
		return "—"
	}
	v, ok := m[key]
	if !ok || v == nil {
		return "—"
	}
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	return fmt.Sprintf("%v", v)
}

// intOrDash extracts an integer-ish field (json numbers arrive as float64).
func intOrDash(row any, key string) string {
	m, ok := row.(map[string]any)
	if !ok {
		return "—"
	}
	v, ok := m[key]
	if !ok || v == nil {
		return "—"
	}
	switch x := v.(type) {
	case float64:
		return render.FmtInt(int(x))
	case int:
		return render.FmtInt(x)
	case int64:
		return render.FmtInt(int(x))
	}
	return fmt.Sprintf("%v", v)
}

// floatOrDash extracts a float-ish field formatted to one decimal.
func floatOrDash(row any, key string) string {
	m, ok := row.(map[string]any)
	if !ok {
		return "—"
	}
	v, ok := m[key]
	if !ok || v == nil {
		return "—"
	}
	switch x := v.(type) {
	case float64:
		return render.FmtFloat1(x)
	case int:
		return render.FmtFloat1(float64(x))
	case int64:
		return render.FmtFloat1(float64(x))
	}
	return fmt.Sprintf("%v", v)
}

// ptr returns a pointer to its argument — useful when populating client params
// structs whose fields are pointer-to-typedef (e.g., *CompanyIds where CompanyIds = string).
func ptr[T any](v T) *T { return &v }

// parseDate converts a YYYY-MM-DD CLI flag value into the openapi runtime
// Date wrapper the generated client expects. flagName is used in the error
// message so users see which flag was bad.
func parseDate(raw, flagName string) (openapi_types.Date, error) {
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return openapi_types.Date{}, cliexit.Newf(cliexit.BadInput,
			"invalid --%s %q: expected YYYY-MM-DD (%v)", flagName, raw, err)
	}
	return openapi_types.Date{Time: t}, nil
}

// extractRows returns the array at body[key] cast to []map[string]any. Non-map
// entries are filtered out. Nil body or non-array values yield nil so callers
// can range without nil-checking.
func extractRows(body map[string]any, key string) []map[string]any {
	if body == nil {
		return nil
	}
	raw, ok := body[key]
	if !ok || raw == nil {
		return nil
	}
	arr, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(arr))
	for _, item := range arr {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// floatField returns the float value of m[key] for sort comparisons. Missing,
// nil, or non-numeric values return -Inf so rows with null headline metrics
// sort to the bottom of a descending sort instead of displacing real data.
func floatField(m map[string]any, key string) float64 {
	v, ok := m[key]
	if !ok || v == nil {
		return math.Inf(-1)
	}
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	}
	return math.Inf(-1)
}

// validateEnum runs the generated client's `.Valid()` method on the user's
// flag value. It returns a BadInput exit error when invalid. The mk callback
// converts the raw string into the typed enum so each caller can stay
// type-safe without copying boilerplate.
func validateEnum[T interface{ Valid() bool }](raw string, mk func(string) T, name string) (T, error) {
	v := mk(raw)
	if !v.Valid() {
		var zero T
		return zero, cliexit.Newf(cliexit.BadInput, "invalid --%s value %q", name, raw)
	}
	return v, nil
}
