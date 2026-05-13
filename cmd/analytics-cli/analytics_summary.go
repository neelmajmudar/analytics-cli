package main

import (
	"encoding/json"
	"strings"

	"github.com/spf13/cobra"

	"github.com/neelmajmudar/analytics-cli/internal/apiclient"
	"github.com/neelmajmudar/analytics-cli/internal/client"
	"github.com/neelmajmudar/analytics-cli/internal/render"
)

// Flag values for `analytics summary`. The matrix forbids `personId` and
// date params here — those flags are deliberately not registered.
var (
	summaryCompanyID       string
	summaryCompanyIDs      string
	summaryPersonIDs       string
	summarySource          string
	summaryIncludeReposts  bool
	summaryOnlyReposts     bool
)

func init() {
	f := analyticsSummaryCmd.Flags()
	f.StringVar(&summaryCompanyID, "company-id", "",
		"single company UUID (loses to --company-ids)")
	f.StringVar(&summaryCompanyIDs, "company-ids", "",
		"comma-separated company UUIDs (wins over --company-id)")
	f.StringVar(&summaryPersonIDs, "person-ids", "",
		"comma-separated person UUIDs")
	f.StringVar(&summarySource, "source", "",
		"author source: company|people (ignored when --person-ids is set)")
	f.BoolVar(&summaryIncludeReposts, "include-reposts", true,
		"include repost rows (only sent when explicitly set to false)")
	f.BoolVar(&summaryOnlyReposts, "only-reposts", false,
		"restrict to reposts only (only sent when true)")

	analyticsCmd.AddCommand(analyticsSummaryCmd)
}

var analyticsSummaryCmd = &cobra.Command{
	Use:   "summary",
	Short: "Aggregate counts across companies, people, and posts",
	RunE: func(cmd *cobra.Command, args []string) error {
		params := &client.GetSummaryStatsParams{}

		if summaryCompanyIDs != "" {
			params.CompanyIds = ptr(client.CompanyIds(summaryCompanyIDs))
		}
		if summaryCompanyID != "" {
			id, err := parseUUID(summaryCompanyID, "company id")
			if err != nil {
				return err
			}
			params.CompanyId = ptr(client.CompanyId(id))
		}
		if summaryPersonIDs != "" {
			params.PersonIds = ptr(client.PersonIds(summaryPersonIDs))
		}
		if summarySource != "" {
			v, err := validateEnum(strings.ToLower(summarySource),
				func(s string) client.GetSummaryStatsParamsSource {
					return client.GetSummaryStatsParamsSource(s)
				}, "source")
			if err != nil {
				return err
			}
			params.Source = ptr(v)
		}
		if cmd.Flags().Changed("include-reposts") && !summaryIncludeReposts {
			v := client.IncludeReposts(false)
			params.IncludeReposts = &v
		}
		if summaryOnlyReposts {
			v := client.OnlyReposts(true)
			params.OnlyReposts = &v
		}

		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetSummaryStatsWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}

		// The typed JSON200 is `*map[string]interface{}` (permissive shell).
		// Guard against nil and decode defensively.
		body := map[string]any{}
		if resp.JSON200 != nil {
			body = map[string]any(*resp.JSON200)
		} else if len(resp.Body) > 0 {
			_ = json.Unmarshal(resp.Body, &body)
		}

		if resolveMode() == render.ModeJSON {
			return render.WriteJSON(cmd.OutOrStdout(), body, flagCompact)
		}
		return writeSummaryTable(cmd, body)
	},
}

// writeSummaryTable renders the summary stats as a two-row "field/value" style
// table. Columns are built from a single map[string]any.
func writeSummaryTable(cmd *cobra.Command, body map[string]any) error {
	// Single row: each column reads one well-known field.
	rows := []any{body}
	cols := []render.Column{
		{Header: "Total Companies", Fmt: func(r any) string { return intOrDash(r, "totalCompanies") }},
		{Header: "Total People", Fmt: func(r any) string { return intOrDash(r, "totalPeople") }},
		{Header: "Total Posts", Fmt: func(r any) string { return intOrDash(r, "totalPosts") }},
		{Header: "Classified", Secondary: true, Fmt: func(r any) string { return intOrDash(r, "classifiedPosts") }},
		{Header: "Avg Likes", Secondary: true, Fmt: func(r any) string { return floatOrDash(r, "avgLikes") }},
		{Header: "Avg Comments", Secondary: true, Fmt: func(r any) string { return floatOrDash(r, "avgComments") }},
		{Header: "Top Post Likes", Secondary: true, Fmt: func(r any) string { return intOrDash(r, "topPostLikes") }},
		{Header: "Date Range", Secondary: true, Fmt: func(r any) string { return summaryDateRange(r) }},
	}
	return render.WriteTable(cmd.OutOrStdout(), cols, rows, flagCompact)
}

// summaryDateRange flattens a nested {dateRange: {from, to}} object — or a
// flat {dateFrom, dateTo} pair — into a single "from → to" string.
func summaryDateRange(r any) string {
	m, ok := r.(map[string]any)
	if !ok {
		return "—"
	}
	var from, to string
	if dr, ok := m["dateRange"].(map[string]any); ok {
		from, _ = dr["from"].(string)
		to, _ = dr["to"].(string)
	}
	if from == "" {
		from, _ = m["dateFrom"].(string)
	}
	if to == "" {
		to, _ = m["dateTo"].(string)
	}
	if from == "" && to == "" {
		return "—"
	}
	if from == "" {
		from = "?"
	}
	if to == "" {
		to = "?"
	}
	return from + " → " + to
}

