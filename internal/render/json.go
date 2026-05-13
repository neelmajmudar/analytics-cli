package render

import (
	"encoding/json"
	"fmt"
	"io"
)

// WriteJSON encodes v as JSON to w.
//
// When compact is false the output is indented with two spaces. The output
// always ends with a single trailing newline so it is friendly to shell
// pipelines and editors.
func WriteJSON(w io.Writer, v any, compact bool) error {
	if w == nil {
		return fmt.Errorf("render: WriteJSON: nil writer")
	}

	var (
		buf []byte
		err error
	)
	if compact {
		buf, err = json.Marshal(v)
	} else {
		buf, err = json.MarshalIndent(v, "", "  ")
	}
	if err != nil {
		return fmt.Errorf("render: encode JSON: %w", err)
	}

	if _, err := w.Write(buf); err != nil {
		return fmt.Errorf("render: write JSON: %w", err)
	}
	if _, err := w.Write([]byte{'\n'}); err != nil {
		return fmt.Errorf("render: write newline: %w", err)
	}
	return nil
}
