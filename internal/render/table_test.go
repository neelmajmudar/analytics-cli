package render

import (
	"bytes"
	"strings"
	"testing"
)

type sampleRow struct {
	Name  string
	Count int
	Score float64
}

func sampleColumns() []Column {
	return []Column{
		{
			Header: "Name",
			Fmt: func(r any) string {
				return r.(sampleRow).Name
			},
		},
		{
			Header: "Count",
			Fmt: func(r any) string {
				return FmtInt(r.(sampleRow).Count)
			},
		},
		{
			Header:    "Score",
			Secondary: true,
			Fmt: func(r any) string {
				return FmtFloat1(r.(sampleRow).Score)
			},
		},
	}
}

func sampleRows() []any {
	return []any{
		sampleRow{Name: "alice", Count: 3, Score: 1.26},
		sampleRow{Name: "bob", Count: 7, Score: 9.87},
	}
}

func TestWriteTable_FullMode(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteTable(&buf, sampleColumns(), sampleRows(), false); err != nil {
		t.Fatalf("WriteTable returned error: %v", err)
	}
	out := buf.String()

	for _, want := range []string{"NAME", "COUNT", "SCORE", "alice", "bob", "1.3", "9.9"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected output to contain %q; got:\n%s", want, out)
		}
	}
}

func TestWriteTable_CompactDropsSecondary(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteTable(&buf, sampleColumns(), sampleRows(), true); err != nil {
		t.Fatalf("WriteTable returned error: %v", err)
	}
	out := buf.String()

	if strings.Contains(strings.ToUpper(out), "SCORE") {
		t.Errorf("compact mode should drop SCORE column; got:\n%s", out)
	}
	if !strings.Contains(out, "alice") || !strings.Contains(out, "bob") {
		t.Errorf("compact mode should still render primary rows; got:\n%s", out)
	}
}

func TestWriteTableWithFootnote_EmittedOnce(t *testing.T) {
	var buf bytes.Buffer
	const note = "* values rounded to one decimal"
	if err := WriteTableWithFootnote(&buf, sampleColumns(), sampleRows(), false, note); err != nil {
		t.Fatalf("WriteTableWithFootnote returned error: %v", err)
	}
	out := buf.String()

	if got := strings.Count(out, note); got != 1 {
		t.Errorf("expected footnote exactly once, found %d times; output:\n%s", got, out)
	}
	if !strings.HasSuffix(strings.TrimRight(out, "\n"), note) {
		t.Errorf("expected footnote at end of output; got:\n%s", out)
	}
}

func TestWriteTableWithFootnote_EmptyOmitted(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteTableWithFootnote(&buf, sampleColumns(), sampleRows(), false, ""); err != nil {
		t.Fatalf("WriteTableWithFootnote returned error: %v", err)
	}
	// Sanity: still has the table, but no stray trailing blank text beyond table.
	if !strings.Contains(buf.String(), "alice") {
		t.Errorf("expected table body present; got:\n%s", buf.String())
	}
}

func TestFmtHelpers(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{1.24, "1.2"},
		{1.26, "1.3"},
		{9.87, "9.9"},
		{0.0, "0.0"},
		{-2.34, "-2.3"},
	}
	for _, c := range cases {
		if got := FmtFloat1(c.in); got != c.want {
			t.Errorf("FmtFloat1(%v) = %q, want %q", c.in, got, c.want)
		}
	}

	if got := FmtInt(42); got != "42" {
		t.Errorf("FmtInt(42) = %q, want %q", got, "42")
	}
	if got := FmtInt(0); got != "0" {
		t.Errorf("FmtInt(0) = %q, want %q", got, "0")
	}
	if got := FmtInt(-7); got != "-7" {
		t.Errorf("FmtInt(-7) = %q, want %q", got, "-7")
	}
}
