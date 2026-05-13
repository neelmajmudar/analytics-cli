// Package render provides output rendering primitives for the analytics-cli.
//
// It supports two output modes: JSON (machine-readable) and table
// (human-readable). The Resolve helper picks a mode based on an explicit
// flag and on whether the target file descriptor is a TTY.
package render

import (
	"io"
	"os"

	"github.com/mattn/go-isatty"
)

// Mode describes how output should be rendered.
type Mode int

const (
	// ModeAuto is the zero value; callers should treat it as "not yet resolved"
	// and pass it through Resolve before rendering.
	ModeAuto Mode = iota
	// ModeJSON renders output as JSON. Suitable for piping/scripting.
	ModeJSON
	// ModeTable renders output as a human-friendly table.
	ModeTable
)

// String returns a stable, lowercase identifier for the mode.
func (m Mode) String() string {
	switch m {
	case ModeJSON:
		return "json"
	case ModeTable:
		return "table"
	case ModeAuto:
		return "auto"
	default:
		return "unknown"
	}
}

// Resolve selects an output mode.
//
// It returns ModeJSON when jsonFlag is true, when out is nil, or when out is
// not a terminal (e.g. a pipe or redirect). Otherwise it returns ModeTable.
func Resolve(jsonFlag bool, out *os.File) Mode {
	if jsonFlag {
		return ModeJSON
	}
	if out == nil {
		return ModeJSON
	}
	if !isatty.IsTerminal(out.Fd()) {
		return ModeJSON
	}
	return ModeTable
}

// Options bundles common rendering knobs.
type Options struct {
	// Compact drops secondary table columns and emits dense JSON.
	Compact bool
	// JSON forces JSON output regardless of TTY detection.
	JSON bool
	// Out is the destination writer.
	Out io.Writer
}
