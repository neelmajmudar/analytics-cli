package compare

import (
	"bytes"
	"strings"
	"testing"
)

// floatPtr is a tiny helper so test literals can take the address of a
// constant — Go won't let you do `&3.14` inline.
func floatPtr(v float64) *float64 { return &v }

// makeSyntheticReport assembles a Report directly (bypassing HTTP) so the
// table/JSON rendering logic can be exercised in isolation. The fixture is
// designed to hit every interesting branch:
//
//   - "ai" only appears in a focal (tests union ordering + missing-baseline n/a)
//   - "career" has totalPosts < 5 in focal A (tests LowN marking + footnote)
//   - "culture" has baseline avg = 0 (tests DeltaPct nil → "n/a")
//   - "product" has clean math on both focals (tests delta computation)
//
// Categories are deliberately defined out of alphabetical order so the
// ordering assertion is meaningful.
func makeSyntheticReport() *Report {
	baseline := []CategoryRow{
		{Category: "product", Label: "Product", Avg: 100, TotalPosts: 50},
		{Category: "culture", Label: "Culture", Avg: 0, TotalPosts: 10},
		{Category: "career", Label: "Career", Avg: 40, TotalPosts: 20},
	}
	baseIdx := indexByCategory(baseline)

	// Focal A: low-n on "career", introduces "ai".
	focalARows := []CategoryRow{
		{Category: "ai", Avg: 250, TotalPosts: 6},
		{Category: "product", Avg: 150, TotalPosts: 10},
		{Category: "career", Avg: 80, TotalPosts: 3}, // LowN
		{Category: "culture", Avg: 5, TotalPosts: 7}, // baseline 0 → n/a
	}
	// Focal B: all healthy n, doesn't have "ai".
	focalBRows := []CategoryRow{
		{Category: "product", Avg: 80, TotalPosts: 20},
		{Category: "career", Avg: 40, TotalPosts: 20},
		{Category: "culture", Avg: 0, TotalPosts: 5},
	}

	return &Report{
		Baseline: baseline,
		Focals: []Focal{
			{CompanyID: "aaaa", Name: "Acme", Deltas: computeDeltas(focalARows, baseIdx)},
			{CompanyID: "bbbb", Name: "Beta", Deltas: computeDeltas(focalBRows, baseIdx)},
		},
	}
}

func TestComputeDeltas_BaselineZeroYieldsNilPct(t *testing.T) {
	baseline := indexByCategory([]CategoryRow{
		{Category: "culture", Avg: 0, TotalPosts: 10},
	})
	deltas := computeDeltas([]CategoryRow{{Category: "culture", Avg: 5, TotalPosts: 7}}, baseline)
	if len(deltas) != 1 {
		t.Fatalf("want 1 delta, got %d", len(deltas))
	}
	if deltas[0].DeltaPct != nil {
		t.Errorf("baseline=0 should yield nil DeltaPct, got %v", *deltas[0].DeltaPct)
	}
}

func TestComputeDeltas_Math(t *testing.T) {
	baseline := indexByCategory([]CategoryRow{
		{Category: "product", Avg: 100, TotalPosts: 50},
	})
	deltas := computeDeltas([]CategoryRow{{Category: "product", Avg: 150, TotalPosts: 10}}, baseline)
	if deltas[0].DeltaPct == nil {
		t.Fatalf("want non-nil DeltaPct")
	}
	if got := *deltas[0].DeltaPct; got != 50 {
		t.Errorf("delta pct: want 50, got %v", got)
	}
}

func TestComputeDeltas_LowN(t *testing.T) {
	baseline := indexByCategory([]CategoryRow{
		{Category: "career", Avg: 40, TotalPosts: 20},
	})
	deltas := computeDeltas([]CategoryRow{{Category: "career", Avg: 80, TotalPosts: 3}}, baseline)
	if !deltas[0].LowN {
		t.Errorf("totalPosts=3 should be LowN")
	}

	deltas = computeDeltas([]CategoryRow{{Category: "career", Avg: 80, TotalPosts: 5}}, baseline)
	if deltas[0].LowN {
		t.Errorf("totalPosts=5 should NOT be LowN (threshold is < 5)")
	}
}

func TestUnionCategoryOrder_AlphabeticalAndUnion(t *testing.T) {
	r := makeSyntheticReport()
	got := unionCategoryOrder(r)
	want := []string{"ai", "career", "culture", "product"}
	if len(got) != len(want) {
		t.Fatalf("category count: want %d, got %d (%v)", len(want), len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("category order[%d]: want %q, got %q (full: %v)", i, want[i], got[i], got)
		}
	}
}

func TestRender_TableMarksLowNAndEmitsFootnote(t *testing.T) {
	r := makeSyntheticReport()
	var buf bytes.Buffer
	if err := Render(&buf, r, false /*jsonOut*/, false /*compact*/); err != nil {
		t.Fatalf("Render: %v", err)
	}
	out := buf.String()

	// Footnote must appear because focal A has totalPosts=3 on "career".
	const footnote = "* fewer than 5 focal posts"
	if !strings.Contains(out, footnote) {
		t.Errorf("expected footnote %q in output:\n%s", footnote, out)
	}
	// The career row should carry the "* " marker. We can't easily target a
	// specific cell in the rendered table, but "* Career" should be present
	// because labelFor picks the label.
	if !strings.Contains(out, "* Career") {
		t.Errorf("expected '* Career' marker in output:\n%s", out)
	}
	// "n/a" should appear for the culture row's delta (baseline=0) and for
	// Beta's "ai" cells (category missing from focal B).
	if !strings.Contains(out, "n/a") {
		t.Errorf("expected 'n/a' for baseline=0 / missing category, got:\n%s", out)
	}
}

func TestRender_TableNoFootnoteWhenNoLowN(t *testing.T) {
	// Build a report with only healthy n values to confirm the footnote is
	// suppressed when nothing triggers it.
	baseline := []CategoryRow{{Category: "product", Label: "Product", Avg: 100, TotalPosts: 50}}
	idx := indexByCategory(baseline)
	r := &Report{
		Baseline: baseline,
		Focals: []Focal{
			{CompanyID: "x", Name: "X", Deltas: computeDeltas(
				[]CategoryRow{{Category: "product", Avg: 110, TotalPosts: 20}}, idx)},
		},
	}
	var buf bytes.Buffer
	if err := Render(&buf, r, false, false); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.Contains(buf.String(), "fewer than 5") {
		t.Errorf("did not expect footnote in clean report:\n%s", buf.String())
	}
	if strings.Contains(buf.String(), "* Product") {
		t.Errorf("did not expect '* Product' marker:\n%s", buf.String())
	}
}

func TestRender_JSONShape(t *testing.T) {
	r := makeSyntheticReport()
	var buf bytes.Buffer
	if err := Render(&buf, r, true /*jsonOut*/, true /*compact*/); err != nil {
		t.Fatalf("Render JSON: %v", err)
	}
	out := buf.String()
	// Compact JSON must end with a single newline (mirrors render.WriteJSON
	// behavior so pipeline users don't get two trailing newlines).
	if !strings.HasSuffix(out, "\n") {
		t.Errorf("compact JSON should end with newline")
	}
	// Spot-check the shape: top-level keys "baseline" and "focals" must exist.
	for _, k := range []string{`"baseline"`, `"focals"`, `"deltaPct"`} {
		if !strings.Contains(out, k) {
			t.Errorf("expected key %s in JSON output:\n%s", k, out)
		}
	}
	// DeltaPct=nil for the culture row should serialize as `null`, not 0.
	if !strings.Contains(out, `"deltaPct":null`) {
		t.Errorf("expected nil DeltaPct to serialize as null:\n%s", out)
	}
}
