// Package compare orchestrates side-by-side comparison commands against the
// LinkedIn analytics API. The categories sub-package is the headline command:
// it fans out N+1 calls to /api/analytics/category-performance (one baseline,
// one per focal company) and renders the deltas as a table or JSON.
package compare

import (
	"context"
	"fmt"
	"io"
	"sort"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"

	"github.com/neelmajmudar/analytics-cli/internal/apiclient"
	"github.com/neelmajmudar/analytics-cli/internal/client"
	"github.com/neelmajmudar/analytics-cli/internal/cliexit"
	"github.com/neelmajmudar/analytics-cli/internal/render"
)

// Options carries the user-supplied filters for `compare categories`.
//
// Pointer fields differentiate "not set" (nil — omit from request) from a
// zero-valued boolean the user explicitly chose. Strings use "" as the
// sentinel for "don't send".
type Options struct {
	CompanyIDs     []string // focal companies; len >= 1 enforced by caller
	IncludeReposts *bool    // nil means "don't send"
	OnlyReposts    *bool
	Source         string // "" means "don't send"; "company" or "people"
	DateFrom       string // "" means "don't send"
	DateTo         string
}

// CategoryRow is a flattened view of a single CategoryPerformanceRow we care
// about for rendering. Only the fields used by the comparison are kept.
type CategoryRow struct {
	Category   string  `json:"category"`
	Label      string  `json:"label"`
	Color      string  `json:"color,omitempty"`
	Avg        float64 `json:"robustAvgEngagement"`
	TotalPosts int     `json:"totalPosts"`
}

// FocalDelta is the per-category comparison between a focal company and the
// baseline. DeltaPct is a pointer so we can distinguish "0% delta" from
// "baseline was zero, no meaningful comparison".
type FocalDelta struct {
	Category    string   `json:"category"`
	FocalAvg    float64  `json:"focalRobustAvgEngagement"`
	BaselineAvg float64  `json:"baselineRobustAvgEngagement"`
	DeltaPct    *float64 `json:"deltaPct"` // nil = baseline 0 → n/a
	TotalPosts  int      `json:"focalTotalPosts"`
	LowN        bool     `json:"lowN"` // totalPosts < 5
}

// Focal pairs the focal company's id (and best-effort human name) with its
// per-category deltas against the baseline.
type Focal struct {
	CompanyID string       `json:"companyId"`
	Name      string       `json:"name,omitempty"`
	Deltas    []FocalDelta `json:"deltas"`
}

// Report is the wire-shape returned by Run and consumed by Render.
type Report struct {
	Baseline []CategoryRow `json:"baseline"`
	Focals   []Focal       `json:"focals"`
}

// lowNThreshold is the inclusive upper bound below which a focal's totalPosts
// triggers the "interpret with caution" footnote. Kept as a package constant
// so tests don't drift from production behavior.
const lowNThreshold = 5

// Run fans out the N+1 HTTP calls and assembles a Report.
//
// Validation: the API endpoint does not honor dateFrom/dateTo, so we reject
// those early with BadInput. CompanyIDs must be a non-empty list of valid
// UUIDs.
//
// Concurrency: the baseline call runs first (its result feeds the deltas),
// then per-focal calls plus the best-effort company-name lookups fan out via
// errgroup. Slots in the focals slice are pre-sized so writes are
// position-stable without locking.
func Run(ctx context.Context, c *apiclient.Client, opts Options) (*Report, error) {
	if len(opts.CompanyIDs) == 0 {
		return nil, cliexit.Newf(cliexit.BadInput, "compare categories: --company-ids requires at least one UUID")
	}
	if opts.DateFrom != "" || opts.DateTo != "" {
		return nil, cliexit.Newf(cliexit.BadInput,
			"compare categories: --date-from / --date-to are not supported by the category-performance endpoint")
	}
	for _, id := range opts.CompanyIDs {
		if _, err := uuid.Parse(id); err != nil {
			return nil, cliexit.Newf(cliexit.BadInput, "compare categories: invalid company id %q: %v", id, err)
		}
	}
	if opts.Source != "" && opts.Source != "company" && opts.Source != "people" {
		return nil, cliexit.Newf(cliexit.BadInput,
			"compare categories: --source must be \"company\" or \"people\" (got %q)", opts.Source)
	}

	// Fan out 1 baseline + N focal category-performance calls + 1 ListCompanies
	// (best-effort name lookup, single request instead of N per-id show calls).
	// All are in flight concurrently; deltas are computed in a serial pass
	// after Wait, since baseline must exist before per-focal deltas can be
	// derived.
	focals := make([]Focal, len(opts.CompanyIDs))
	focalRowsByIdx := make([][]CategoryRow, len(opts.CompanyIDs))
	for i, id := range opts.CompanyIDs {
		focals[i].CompanyID = id
	}

	var baseline []CategoryRow
	var idToName map[string]string

	g, gctx := errgroup.WithContext(ctx)

	// Baseline call. Captured into the closure-local `baseline` slot.
	g.Go(func() error {
		baseParams := buildParams(opts, "")
		baseResp, err := c.GetCategoryPerformanceWithResponse(gctx, baseParams)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(baseResp.StatusCode(), baseResp.Body); mErr != nil {
			return mErr
		}
		baseline = flattenResult(baseResp.JSON200)
		return nil
	})

	// Per-focal category-performance calls. Each stores its flattened rows in
	// a pre-sized slot; deltas vs. baseline are computed in a serial pass
	// after Wait so the baseline result is fully populated.
	for i, id := range opts.CompanyIDs {
		i, id := i, id
		g.Go(func() error {
			params := buildParams(opts, id)
			resp, err := c.GetCategoryPerformanceWithResponse(gctx, params)
			if err != nil {
				return apiclient.MapTransport(err)
			}
			if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
				return mErr
			}
			focalRowsByIdx[i] = flattenResult(resp.JSON200)
			return nil
		})
	}

	// Single ListCompanies call for the best-effort id→name mapping. Failure
	// is swallowed because the comparison is still meaningful without human
	// labels.
	g.Go(func() error {
		resp, err := c.ListCompaniesWithResponse(gctx)
		if err != nil || resp.StatusCode() != 200 || resp.JSON200 == nil {
			return nil
		}
		m := make(map[string]string, len(*resp.JSON200))
		for _, co := range *resp.JSON200 {
			id, _ := co["id"].(string)
			name, _ := co["name"].(string)
			if id != "" && name != "" {
				m[id] = name
			}
		}
		idToName = m
		return nil
	})

	if err := g.Wait(); err != nil {
		return nil, err
	}

	// Post-process: compute deltas and stitch in names. Pure CPU work, cheap.
	baselineByCategory := indexByCategory(baseline)
	for i := range focals {
		focals[i].Deltas = computeDeltas(focalRowsByIdx[i], baselineByCategory)
		if n, ok := idToName[focals[i].CompanyID]; ok {
			focals[i].Name = n
		}
	}

	return &Report{Baseline: baseline, Focals: focals}, nil
}

// buildParams translates Options into the generated params struct. When
// focalID is non-empty it is sent as `companyIds` so the endpoint filters to
// that single focal; an empty string requests the aggregate baseline.
func buildParams(opts Options, focalID string) *client.GetCategoryPerformanceParams {
	p := &client.GetCategoryPerformanceParams{}
	if focalID != "" {
		ids := client.CompanyIds(focalID)
		p.CompanyIds = &ids
	}
	if opts.IncludeReposts != nil {
		v := client.IncludeReposts(*opts.IncludeReposts)
		p.IncludeReposts = &v
	}
	if opts.OnlyReposts != nil {
		v := client.OnlyReposts(*opts.OnlyReposts)
		p.OnlyReposts = &v
	}
	if opts.Source != "" {
		s := client.GetCategoryPerformanceParamsSource(opts.Source)
		p.Source = &s
	}
	return p
}

// flattenResult converts the generated CategoryPerformanceResult into the
// minimal shape the compare package operates on. Nil results map to an empty
// slice so callers can range without nil-checking.
func flattenResult(r *client.CategoryPerformanceResult) []CategoryRow {
	if r == nil {
		return nil
	}
	out := make([]CategoryRow, 0, len(r.Categories))
	for _, row := range r.Categories {
		var avg float64
		if row.RobustAvgEngagement != nil {
			avg = float64(*row.RobustAvgEngagement)
		}
		out = append(out, CategoryRow{
			Category:   row.Category,
			Label:      row.Label,
			Color:      row.Color,
			Avg:        avg,
			TotalPosts: row.TotalPosts,
		})
	}
	return out
}

// indexByCategory builds a lookup table keyed by the canonical category id
// for use during delta computation.
func indexByCategory(rows []CategoryRow) map[string]CategoryRow {
	idx := make(map[string]CategoryRow, len(rows))
	for _, r := range rows {
		idx[r.Category] = r
	}
	return idx
}

// computeDeltas produces one FocalDelta per focal-side row. A nil DeltaPct
// signals "baseline is zero or absent" — we propagate that downstream rather
// than silently emitting +inf or 0.
func computeDeltas(focalRows []CategoryRow, baseline map[string]CategoryRow) []FocalDelta {
	out := make([]FocalDelta, 0, len(focalRows))
	for _, fr := range focalRows {
		base, hasBase := baseline[fr.Category]
		d := FocalDelta{
			Category:   fr.Category,
			FocalAvg:   fr.Avg,
			TotalPosts: fr.TotalPosts,
			LowN:       fr.TotalPosts < lowNThreshold,
		}
		if hasBase {
			d.BaselineAvg = base.Avg
			if base.Avg != 0 {
				pct := (fr.Avg - base.Avg) / base.Avg * 100
				d.DeltaPct = &pct
			}
		}
		out = append(out, d)
	}
	return out
}

// Render emits the Report as JSON when jsonOut is true, otherwise as a
// side-by-side ASCII table. The compact flag controls minified JSON and is
// forwarded to the table renderer (which uses it to drop secondary columns —
// the compare table has none, so it's effectively a passthrough).
func Render(w io.Writer, r *Report, jsonOut, compact bool) error {
	if r == nil {
		return fmt.Errorf("compare: Render: nil report")
	}
	if jsonOut {
		// Delegating to render.WriteJSON keeps the trailing-newline /
		// indent-vs-compact behavior identical to every other command.
		return render.WriteJSON(w, r, compact)
	}
	return writeTable(w, r, compact)
}

// writeTable assembles the side-by-side table.
//
// Category order: alphabetical over the union of baseline + every focal, so
// a category present only in a focal still appears (with a missing-baseline
// row rendered as n/a delta).
//
// Marker rule: any category where any focal flagged LowN gets a "* " prefix
// on the Category cell and triggers the footnote.
func writeTable(w io.Writer, r *Report, compact bool) error {
	categories := unionCategoryOrder(r)

	// Pre-index focals so the column callbacks are O(1) lookups instead of
	// scanning the deltas slice for every cell.
	focalIdx := make([]map[string]FocalDelta, len(r.Focals))
	for i, f := range r.Focals {
		m := make(map[string]FocalDelta, len(f.Deltas))
		for _, d := range f.Deltas {
			m[d.Category] = d
		}
		focalIdx[i] = m
	}
	baselineIdx := make(map[string]CategoryRow, len(r.Baseline))
	for _, b := range r.Baseline {
		baselineIdx[b.Category] = b
	}

	// labelFor prefers the human label when any source has one; falls back to
	// the raw category key so unknown-to-baseline categories still render.
	labelFor := func(cat string) string {
		if b, ok := baselineIdx[cat]; ok && b.Label != "" {
			return b.Label
		}
		return cat
	}

	type rowView struct {
		category string
		lowN     bool
	}
	rows := make([]any, 0, len(categories))
	anyLowN := false
	for _, cat := range categories {
		marked := false
		for _, idx := range focalIdx {
			if d, ok := idx[cat]; ok && d.LowN {
				marked = true
				break
			}
		}
		if marked {
			anyLowN = true
		}
		rows = append(rows, rowView{category: cat, lowN: marked})
	}

	cols := []render.Column{
		{Header: "Category", Fmt: func(row any) string {
			rv := row.(rowView)
			prefix := ""
			if rv.lowN {
				prefix = "* "
			}
			return prefix + labelFor(rv.category)
		}},
		{Header: "Baseline", Fmt: func(row any) string {
			rv := row.(rowView)
			if b, ok := baselineIdx[rv.category]; ok {
				return render.FmtFloat1(b.Avg)
			}
			return "n/a"
		}},
	}
	for i, f := range r.Focals {
		i, f := i, f
		name := f.Name
		if name == "" {
			name = shortID(f.CompanyID)
		}
		cols = append(cols,
			render.Column{Header: name + " Avg", Fmt: func(row any) string {
				rv := row.(rowView)
				if d, ok := focalIdx[i][rv.category]; ok {
					return render.FmtFloat1(d.FocalAvg)
				}
				return "n/a"
			}},
			render.Column{Header: name + " Δ%", Fmt: func(row any) string {
				rv := row.(rowView)
				d, ok := focalIdx[i][rv.category]
				if !ok || d.DeltaPct == nil {
					return "n/a"
				}
				return render.FmtFloat1(*d.DeltaPct) + "%"
			}},
			render.Column{Header: name + " n", Fmt: func(row any) string {
				rv := row.(rowView)
				if d, ok := focalIdx[i][rv.category]; ok {
					return render.FmtInt(d.TotalPosts)
				}
				return "n/a"
			}},
		)
	}

	footnote := ""
	if anyLowN {
		footnote = "* fewer than 5 focal posts — interpret with caution"
	}
	return render.WriteTableWithFootnote(w, cols, rows, compact, footnote)
}

// unionCategoryOrder returns the alphabetically sorted union of category
// keys across the baseline and every focal. Stable order matters so repeated
// runs against the same data produce diffable output.
func unionCategoryOrder(r *Report) []string {
	seen := make(map[string]struct{})
	for _, b := range r.Baseline {
		seen[b.Category] = struct{}{}
	}
	for _, f := range r.Focals {
		for _, d := range f.Deltas {
			seen[d.Category] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// shortID returns the first 8 hex chars of a UUID for use as a column header
// fallback when the company-name lookup failed. Keeps table widths sane.
func shortID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}
