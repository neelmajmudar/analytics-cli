package render

import (
	"bytes"
	"strings"
	"testing"
)

func TestWriteJSON_Pretty(t *testing.T) {
	var buf bytes.Buffer
	v := map[string]any{"name": "alice", "count": 3}
	if err := WriteJSON(&buf, v, false); err != nil {
		t.Fatalf("WriteJSON returned error: %v", err)
	}
	out := buf.String()

	if !strings.Contains(out, "\n  \"") {
		t.Errorf("expected pretty (indented) output; got:\n%s", out)
	}
	if !strings.HasSuffix(out, "\n") {
		t.Errorf("expected trailing newline; got %q", out)
	}
	// Exactly one trailing newline (no double newline).
	if strings.HasSuffix(out, "\n\n") {
		t.Errorf("expected single trailing newline; got %q", out)
	}
}

func TestWriteJSON_Compact(t *testing.T) {
	var buf bytes.Buffer
	v := map[string]any{"name": "alice", "count": 3}
	if err := WriteJSON(&buf, v, true); err != nil {
		t.Fatalf("WriteJSON returned error: %v", err)
	}
	out := buf.String()

	if strings.Contains(out, "\n  ") {
		t.Errorf("expected compact output without indentation; got:\n%s", out)
	}
	if !strings.HasSuffix(out, "\n") {
		t.Errorf("expected trailing newline; got %q", out)
	}
	// Compact output should be a single line (plus trailing newline).
	trimmed := strings.TrimRight(out, "\n")
	if strings.Contains(trimmed, "\n") {
		t.Errorf("expected compact output on a single line; got:\n%s", out)
	}
}

func TestWriteJSON_NilWriter(t *testing.T) {
	if err := WriteJSON(nil, map[string]int{"a": 1}, false); err == nil {
		t.Errorf("expected error for nil writer, got nil")
	}
}

func TestWriteJSON_EncodeError(t *testing.T) {
	var buf bytes.Buffer
	// Channels cannot be encoded as JSON.
	err := WriteJSON(&buf, make(chan int), false)
	if err == nil {
		t.Errorf("expected encode error for unsupported type, got nil")
	}
}
