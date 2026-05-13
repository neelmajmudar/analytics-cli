package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/neelmajmudar/analytics-cli/internal/apiclient"
	"github.com/neelmajmudar/analytics-cli/internal/client"
	"github.com/neelmajmudar/analytics-cli/internal/render"
)

// Flag values for `analytics categories breakdown`.
var (
	catBrkCompanyID      string
	catBrkCompanyIDs     string
	catBrkPersonID       string
	catBrkPersonIDs      string
	catBrkSource         string
	catBrkDateFrom       string
	catBrkDateTo         string
	catBrkIncludeReposts bool
	catBrkOnlyReposts    bool
)

// Flag values for `analytics categories over-time`. No dateFrom/dateTo per
// the matrix; aggregation defaults to daily.
var (
	catOTCompanyID      string
	catOTCompanyIDs     string
	catOTPersonID       string
	catOTPersonIDs      string
	catOTSource         string
	catOTAggregation    string
	catOTIncludeReposts bool
	catOTOnlyReposts    bool
)

// Flag values for `analytics categories performance` — the headline command.
// No dates.
var (
	catPerfCompanyID      string
	catPerfCompanyIDs     string
	catPerfPersonID       string
	catPerfPersonIDs      string
	catPerfSource         string
	catPerfIncludeReposts bool
	catPerfOnlyReposts    bool
)

func init() {
	// breakdown
	b := categoryBreakdownCmd.Flags()
	b.StringVar(&catBrkCompanyID, "company-id", "", "single company UUID (loses to --company-ids)")
	b.StringVar(&catBrkCompanyIDs, "company-ids", "", "comma-separated company UUIDs (wins over --company-id)")
	b.StringVar(&catBrkPersonID, "person-id", "", "single person UUID (loses to --person-ids)")
	b.StringVar(&catBrkPersonIDs, "person-ids", "", "comma-separated person UUIDs (wins over --person-id)")
	b.StringVar(&catBrkSource, "source", "", "author source: company|people")
	b.StringVar(&catBrkDateFrom, "date-from", "", "inclusive lower bound (YYYY-MM-DD)")
	b.StringVar(&catBrkDateTo, "date-to", "", "inclusive upper bound (YYYY-MM-DD)")
	b.BoolVar(&catBrkIncludeReposts, "include-reposts", true, "include reposts (only sent when explicitly false)")
	b.BoolVar(&catBrkOnlyReposts, "only-reposts", false, "restrict to reposts (only sent when true)")

	// over-time
	o := categoryOverTimeCmd.Flags()
	o.StringVar(&catOTCompanyID, "company-id", "", "single company UUID (loses to --company-ids)")
	o.StringVar(&catOTCompanyIDs, "company-ids", "", "comma-separated company UUIDs (wins over --company-id)")
	o.StringVar(&catOTPersonID, "person-id", "", "single person UUID (loses to --person-ids)")
	o.StringVar(&catOTPersonIDs, "person-ids", "", "comma-separated person UUIDs (wins over --person-id)")
	o.StringVar(&catOTSource, "source", "", "author source: company|people")
	o.StringVar(&catOTAggregation, "aggregation", "", "bucket: daily|weekly|monthly|quarterly (default daily)")
	o.BoolVar(&catOTIncludeReposts, "include-reposts", true, "include reposts (only sent when explicitly false)")
	o.BoolVar(&catOTOnlyReposts, "only-reposts", false, "restrict to reposts (only sent when true)")

	// performance — the locked-design headline command
	p := categoryPerformanceCmd.Flags()
	p.StringVar(&catPerfCompanyID, "company-id", "", "single company UUID (loses to --company-ids)")
	p.StringVar(&catPerfCompanyIDs, "company-ids", "", "comma-separated company UUIDs (wins over --company-id)")
	p.StringVar(&catPerfPersonID, "person-id", "", "single person UUID (loses to --person-ids)")
	p.StringVar(&catPerfPersonIDs, "person-ids", "", "comma-separated person UUIDs (wins over --person-id)")
	p.StringVar(&catPerfSource, "source", "", "author source: company|people")
	p.BoolVar(&catPerfIncludeReposts, "include-reposts", true, "include reposts (only sent when explicitly false)")
	p.BoolVar(&catPerfOnlyReposts, "only-reposts", false, "restrict to reposts (only sent when true)")

	analyticsCategoriesCmd.AddCommand(categoryBreakdownCmd, categoryOverTimeCmd, categoryPerformanceCmd)
}


var categoryBreakdownCmd = &cobra.Command{
	Use:   "breakdown",
	Short: "Post counts grouped by category",
	RunE: func(cmd *cobra.Command, args []string) error {
		params := &client.GetCategoryBreakdownParams{}

		if catBrkCompanyIDs != "" {
			params.CompanyIds = ptr(client.CompanyIds(catBrkCompanyIDs))
		}
		if catBrkCompanyID != "" {
			id, err := parseUUID(catBrkCompanyID, "company id")
			if err != nil {
				return err
			}
			params.CompanyId = ptr(client.CompanyId(id))
		}
		if catBrkPersonIDs != "" {
			params.PersonIds = ptr(client.PersonIds(catBrkPersonIDs))
		}
		if catBrkPersonID != "" {
			id, err := parseUUID(catBrkPersonID, "person id")
			if err != nil {
				return err
			}
			params.PersonId = ptr(client.PersonId(id))
		}
		if catBrkSource != "" {
			v, err := validateEnum(strings.ToLower(catBrkSource),
				func(s string) client.GetCategoryBreakdownParamsSource {
					return client.GetCategoryBreakdownParamsSource(s)
				}, "source")
			if err != nil {
				return err
			}
			params.Source = ptr(v)
		}
		if catBrkDateFrom != "" {
			d, err := parseDate(catBrkDateFrom, "date-from")
			if err != nil {
				return err
			}
			params.DateFrom = ptr(client.DateFrom(d))
		}
		if catBrkDateTo != "" {
			d, err := parseDate(catBrkDateTo, "date-to")
			if err != nil {
				return err
			}
			params.DateTo = ptr(client.DateTo(d))
		}
		if cmd.Flags().Changed("include-reposts") && !catBrkIncludeReposts {
			v := client.IncludeReposts(false)
			params.IncludeReposts = &v
		}
		if catBrkOnlyReposts {
			v := client.OnlyReposts(true)
			params.OnlyReposts = &v
		}

		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetCategoryBreakdownWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}

		body := map[string]any{}
		if resp.JSON200 != nil {
			body = map[string]any(*resp.JSON200)
		} else if len(resp.Body) > 0 {
			_ = json.Unmarshal(resp.Body, &body)
		}

		if resolveMode() == render.ModeJSON {
			return render.WriteJSON(cmd.OutOrStdout(), body, flagCompact)
		}
		return writeCategoryBreakdownTable(cmd, body)
	},
}

func writeCategoryBreakdownTable(cmd *cobra.Command, body map[string]any) error {
	// The breakdown payload typically nests entries under one of these keys.
	var entries []map[string]any
	for _, key := range []string{"distribution", "categories", "data"} {
		if rs := extractRows(body, key); len(rs) > 0 {
			entries = rs
			break
		}
	}
	rows := make([]any, len(entries))
	for i, e := range entries {
		rows[i] = e
	}
	cols := []render.Column{
		{Header: "Category", Fmt: func(r any) string { return strOrDash(r, "category") }},
		{Header: "Label", Fmt: func(r any) string { return strOrDash(r, "label") }},
		{Header: "Count", Fmt: func(r any) string { return intOrDash(r, "count") }},
		{Header: "Percentage", Fmt: func(r any) string { return floatOrDash(r, "percentage") }},
		{Header: "Color", Secondary: true, Fmt: func(r any) string { return strOrDash(r, "color") }},
	}
	return render.WriteTable(cmd.OutOrStdout(), cols, rows, flagCompact)
}

var categoryOverTimeCmd = &cobra.Command{
	Use:   "over-time",
	Short: "Category counts bucketed over time",
	RunE: func(cmd *cobra.Command, args []string) error {
		params := &client.GetCategoryOverTimeParams{}

		if catOTCompanyIDs != "" {
			params.CompanyIds = ptr(client.CompanyIds(catOTCompanyIDs))
		}
		if catOTCompanyID != "" {
			id, err := parseUUID(catOTCompanyID, "company id")
			if err != nil {
				return err
			}
			params.CompanyId = ptr(client.CompanyId(id))
		}
		if catOTPersonIDs != "" {
			params.PersonIds = ptr(client.PersonIds(catOTPersonIDs))
		}
		if catOTPersonID != "" {
			id, err := parseUUID(catOTPersonID, "person id")
			if err != nil {
				return err
			}
			params.PersonId = ptr(client.PersonId(id))
		}
		if catOTSource != "" {
			v, err := validateEnum(strings.ToLower(catOTSource),
				func(s string) client.GetCategoryOverTimeParamsSource {
					return client.GetCategoryOverTimeParamsSource(s)
				}, "source")
			if err != nil {
				return err
			}
			params.Source = ptr(v)
		}
		if catOTAggregation != "" {
			v, err := validateEnum(strings.ToLower(catOTAggregation),
				func(s string) client.GetCategoryOverTimeParamsAggregation {
					return client.GetCategoryOverTimeParamsAggregation(s)
				}, "aggregation")
			if err != nil {
				return err
			}
			params.Aggregation = ptr(v)
		}
		if cmd.Flags().Changed("include-reposts") && !catOTIncludeReposts {
			v := client.IncludeReposts(false)
			params.IncludeReposts = &v
		}
		if catOTOnlyReposts {
			v := client.OnlyReposts(true)
			params.OnlyReposts = &v
		}

		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetCategoryOverTimeWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}

		body := map[string]any{}
		if resp.JSON200 != nil {
			body = map[string]any(*resp.JSON200)
		} else if len(resp.Body) > 0 {
			_ = json.Unmarshal(resp.Body, &body)
		}

		// Over-time is high-dimensional (category × time bucket). Table mode
		// emits the full JSON with a one-line hint — anything else loses
		// information.
		if resolveMode() == render.ModeJSON {
			return render.WriteJSON(cmd.OutOrStdout(), body, flagCompact)
		}
		if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Use --json for full time series."); err != nil {
			return err
		}
		return render.WriteJSON(cmd.OutOrStdout(), body, flagCompact)
	},
}

var categoryPerformanceCmd = &cobra.Command{
	Use:   "performance",
	Short: "Per-category engagement metrics (robustAvgEngagement is the headline)",
	RunE: func(cmd *cobra.Command, args []string) error {
		params := &client.GetCategoryPerformanceParams{}

		if catPerfCompanyIDs != "" {
			params.CompanyIds = ptr(client.CompanyIds(catPerfCompanyIDs))
		}
		if catPerfCompanyID != "" {
			id, err := parseUUID(catPerfCompanyID, "company id")
			if err != nil {
				return err
			}
			params.CompanyId = ptr(client.CompanyId(id))
		}
		if catPerfPersonIDs != "" {
			params.PersonIds = ptr(client.PersonIds(catPerfPersonIDs))
		}
		if catPerfPersonID != "" {
			id, err := parseUUID(catPerfPersonID, "person id")
			if err != nil {
				return err
			}
			params.PersonId = ptr(client.PersonId(id))
		}
		if catPerfSource != "" {
			v, err := validateEnum(strings.ToLower(catPerfSource),
				func(s string) client.GetCategoryPerformanceParamsSource {
					return client.GetCategoryPerformanceParamsSource(s)
				}, "source")
			if err != nil {
				return err
			}
			params.Source = ptr(v)
		}
		if cmd.Flags().Changed("include-reposts") && !catPerfIncludeReposts {
			v := client.IncludeReposts(false)
			params.IncludeReposts = &v
		}
		if catPerfOnlyReposts {
			v := client.OnlyReposts(true)
			params.OnlyReposts = &v
		}

		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetCategoryPerformanceWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}

		// JSON200 here is the typed CategoryPerformanceResult (not a permissive
		// map shell), so we still decode the raw body for the generic table
		// renderer to read float32 headline metrics via the map view.
		body := map[string]any{}
		if len(resp.Body) > 0 {
			_ = json.Unmarshal(resp.Body, &body)
		}

		if resolveMode() == render.ModeJSON {
			return render.WriteJSON(cmd.OutOrStdout(), body, flagCompact)
		}
		return writeCategoryPerformanceTable(cmd, body)
	},
}

func writeCategoryPerformanceTable(cmd *cobra.Command, body map[string]any) error {
	cats := extractRows(body, "categories")
	// Headline sort: robustAvgEngagement DESC. Missing values fall to the bottom.
	sort.SliceStable(cats, func(i, j int) bool {
		return floatField(cats[i], "robustAvgEngagement") > floatField(cats[j], "robustAvgEngagement")
	})
	rows := make([]any, len(cats))
	for i, c := range cats {
		rows[i] = c
	}
	cols := []render.Column{
		{Header: "Category", Fmt: func(r any) string { return strOrDash(r, "category") }},
		{Header: "Posts", Fmt: func(r any) string { return intOrDash(r, "totalPosts") }},
		{Header: "AvgEngagement", Fmt: func(r any) string { return floatOrDash(r, "avgEngagement") }},
		// RobustAvgEngagement is the headline metric (locked design).
		{Header: "RobustAvgEngagement", Fmt: func(r any) string { return floatOrDash(r, "robustAvgEngagement") }},
		{Header: "MedianEngagement", Fmt: func(r any) string { return floatOrDash(r, "medianEngagement") }},
		{Header: "AvgLikesPerFollower", Secondary: true, Fmt: func(r any) string { return floatOrDash(r, "avgLikesPerFollower") }},
	}
	return render.WriteTable(cmd.OutOrStdout(), cols, rows, flagCompact)
}

