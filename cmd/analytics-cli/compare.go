package main

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/neelmajmudar/analytics-cli/internal/cliexit"
	"github.com/neelmajmudar/analytics-cli/internal/compare"
	"github.com/neelmajmudar/analytics-cli/internal/render"
)

// Flag values for `compare categories`. Bound once at init time; Cobra fills
// them in before RunE.
var (
	compareCategoriesCompanyIDs    string
	compareCategoriesIncludeRepost bool
	compareCategoriesOnlyReposts   bool
	compareCategoriesSource        string
	compareCategoriesDateFrom      string
	compareCategoriesDateTo        string
)

func init() {
	f := compareCategoriesCmd.Flags()
	f.StringVar(&compareCategoriesCompanyIDs, "company-ids", "",
		"comma-separated focal company UUIDs (required, at least one)")
	f.BoolVar(&compareCategoriesIncludeRepost, "include-reposts", true,
		"include repost rows in the analytics aggregation")
	f.BoolVar(&compareCategoriesOnlyReposts, "only-reposts", false,
		"restrict to repost rows only (wins over --include-reposts=false)")
	f.StringVar(&compareCategoriesSource, "source", "",
		"restrict to \"company\" or \"people\" authored posts")
	f.StringVar(&compareCategoriesDateFrom, "date-from", "",
		"date range start (NOTE: category-performance ignores dates; setting this errors)")
	f.StringVar(&compareCategoriesDateTo, "date-to", "",
		"date range end (NOTE: category-performance ignores dates; setting this errors)")

	compareCmd.AddCommand(compareCategoriesCmd)
}

var compareCategoriesCmd = &cobra.Command{
	Use:   "categories",
	Short: "Compare focal companies against the baseline across post categories",
	Long: "Issues one baseline call plus one per focal company to " +
		"/api/analytics/category-performance, then renders the per-category " +
		"deltas as a side-by-side table (or JSON with --json).",
	RunE: func(cmd *cobra.Command, args []string) error {
		ids := splitAndTrim(compareCategoriesCompanyIDs)
		if len(ids) == 0 {
			return cliexit.Newf(cliexit.BadInput,
				"compare categories: --company-ids requires at least one UUID")
		}
		// Validate UUIDs locally so we fail fast before any HTTP round-trip.
		for _, id := range ids {
			if _, err := parseUUID(id, "company id"); err != nil {
				return err
			}
		}
		// dateFrom/dateTo are unsupported by the endpoint; mirroring the same
		// check that compare.Run performs gives a faster error path and keeps
		// the help text honest.
		if compareCategoriesDateFrom != "" || compareCategoriesDateTo != "" {
			return cliexit.Newf(cliexit.BadInput,
				"compare categories: --date-from / --date-to are not supported by the category-performance endpoint")
		}

		opts := compare.Options{
			CompanyIDs: ids,
			Source:     compareCategoriesSource,
			DateFrom:   compareCategoriesDateFrom,
			DateTo:     compareCategoriesDateTo,
		}
		// Match the analytics-leaf "Changed && !default" gating so we only
		// forward bool flags that diverge from server defaults. The server
		// defaults are includeReposts=true and onlyReposts=false; sending
		// either of those is wire noise. nil means "omit".
		if cmd.Flags().Changed("include-reposts") && !compareCategoriesIncludeRepost {
			v := false
			opts.IncludeReposts = &v
		}
		if cmd.Flags().Changed("only-reposts") && compareCategoriesOnlyReposts {
			v := true
			opts.OnlyReposts = &v
		}

		c, err := ensureClient()
		if err != nil {
			return err
		}
		report, err := compare.Run(rootCtx(), c, opts)
		if err != nil {
			return err
		}
		// resolveMode picks JSON when --json is set OR stdout isn't a TTY,
		// matching the rest of the CLI's "pipe-friendly by default" behavior.
		jsonOut := resolveMode() == render.ModeJSON
		return compare.Render(cmd.OutOrStdout(), report, jsonOut, flagCompact)
	},
}

// splitAndTrim splits a comma-separated flag value, trims whitespace, and
// drops empty segments. Lives here (rather than helpers.go) because helpers
// is off-limits for this command.
func splitAndTrim(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
