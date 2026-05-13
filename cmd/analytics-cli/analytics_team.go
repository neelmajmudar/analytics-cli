package main

import (
	"fmt"
	"io"
	"sort"

	"github.com/spf13/cobra"

	"github.com/neelmajmudar/analytics-cli/internal/apiclient"
	"github.com/neelmajmudar/analytics-cli/internal/cliexit"
	"github.com/neelmajmudar/analytics-cli/internal/client"
	"github.com/neelmajmudar/analytics-cli/internal/render"
)

// Flag values for the team leaves. Bound once in init(); each RunE forwards
// only the params the user explicitly set, with required-flag enforcement
// done via MarkFlagRequired plus an extra cross-flag guard on team-performance
// (which accepts companyId OR personIds — Cobra has no native "one-of").
var (
	// team performance
	teamPerfCompanyId      string
	teamPerfPersonIds      string
	teamPerfDateFrom       string
	teamPerfDateTo         string
	teamPerfAggregation    string
	teamPerfIncludeReposts bool
	teamPerfOnlyReposts    bool

	// team coordination
	teamCoordCompanyId      string
	teamCoordIncludeReposts bool
	teamCoordOnlyReposts    bool

	// team post-performance
	teamPostPersonId       string
	teamPostDateFrom       string
	teamPostDateTo         string
	teamPostIncludeReposts bool
)

func init() {
	// post-performance attaches under the team group for CLI consistency,
	// even though the backend route lives at /api/analytics/post-performance.
	analyticsTeamCmd.AddCommand(teamPerformanceCmd, teamCoordinationCmd, teamPostPerformanceCmd)

	// team performance — companyId XOR/OR personIds; backend 400s otherwise.
	tpf := teamPerformanceCmd.Flags()
	tpf.StringVar(&teamPerfCompanyId, "company-id", "", "single company UUID (companyIds is NOT honored for this endpoint)")
	tpf.StringVar(&teamPerfPersonIds, "person-ids", "", "comma-separated person UUIDs (singular --person-id is NOT honored)")
	tpf.StringVar(&teamPerfDateFrom, "date-from", "", "inclusive lower bound on post_date (YYYY-MM-DD)")
	tpf.StringVar(&teamPerfDateTo, "date-to", "", "inclusive upper bound on post_date (YYYY-MM-DD)")
	tpf.StringVar(&teamPerfAggregation, "aggregation", "", "time bucket (daily|weekly|monthly|quarterly); backend default monthly")
	tpf.BoolVar(&teamPerfIncludeReposts, "include-reposts", true, "include reposts (default true; pass --include-reposts=false to exclude)")
	tpf.BoolVar(&teamPerfOnlyReposts, "only-reposts", false, "restrict to reposts only (wins over --include-reposts=false)")

	// team coordination — companyId is REQUIRED.
	tcf := teamCoordinationCmd.Flags()
	tcf.StringVar(&teamCoordCompanyId, "company-id", "", "single company UUID (required)")
	tcf.BoolVar(&teamCoordIncludeReposts, "include-reposts", true, "include reposts (default true; pass --include-reposts=false to exclude)")
	tcf.BoolVar(&teamCoordOnlyReposts, "only-reposts", false, "restrict to reposts only (wins over --include-reposts=false)")
	_ = teamCoordinationCmd.MarkFlagRequired("company-id")

	// team post-performance — personId is REQUIRED; no onlyReposts.
	tppf := teamPostPerformanceCmd.Flags()
	tppf.StringVar(&teamPostPersonId, "person-id", "", "single person UUID (required)")
	tppf.StringVar(&teamPostDateFrom, "date-from", "", "inclusive lower bound on post_date (YYYY-MM-DD)")
	tppf.StringVar(&teamPostDateTo, "date-to", "", "inclusive upper bound on post_date (YYYY-MM-DD)")
	tppf.BoolVar(&teamPostIncludeReposts, "include-reposts", true, "include reposts (default true; pass --include-reposts=false to exclude)")
	_ = teamPostPerformanceCmd.MarkFlagRequired("person-id")
}

var teamPerformanceCmd = &cobra.Command{
	Use:   "performance",
	Short: "Team member performance for a company (or a custom person roster)",
	RunE: func(cmd *cobra.Command, args []string) error {
		// Backend requires at least one of companyId / personIds — surface
		// that as BadInput BEFORE making the HTTP call so users get a clear,
		// fast error instead of a generic 400.
		if teamPerfCompanyId == "" && teamPerfPersonIds == "" {
			return cliexit.Newf(cliexit.BadInput,
				"team performance requires --company-id or --person-ids (otherwise the backend returns 400)")
		}

		params := &client.GetTeamPerformanceParams{}

		if teamPerfCompanyId != "" {
			id, err := parseUUID(teamPerfCompanyId, "company id")
			if err != nil {
				return err
			}
			params.CompanyId = ptr[client.CompanyId](id)
		}
		if teamPerfPersonIds != "" {
			params.PersonIds = ptr[client.PersonIds](teamPerfPersonIds)
		}
		if teamPerfDateFrom != "" {
			d, err := parseDate(teamPerfDateFrom, "date-from")
			if err != nil {
				return err
			}
			params.DateFrom = ptr[client.DateFrom](d)
		}
		if teamPerfDateTo != "" {
			d, err := parseDate(teamPerfDateTo, "date-to")
			if err != nil {
				return err
			}
			params.DateTo = ptr[client.DateTo](d)
		}
		if teamPerfAggregation != "" {
			v, err := validateEnum(teamPerfAggregation,
				func(s string) client.GetTeamPerformanceParamsAggregation {
					return client.GetTeamPerformanceParamsAggregation(s)
				}, "aggregation")
			if err != nil {
				return err
			}
			params.Aggregation = ptr(v)
		}
		if cmd.Flags().Changed("include-reposts") && !teamPerfIncludeReposts {
			params.IncludeReposts = ptr[client.IncludeReposts](false)
		}
		if cmd.Flags().Changed("only-reposts") && teamPerfOnlyReposts {
			params.OnlyReposts = ptr[client.OnlyReposts](true)
		}

		c, err := ensureClient()
		if err != nil {
			return err
		}
		resp, err := c.GetTeamPerformanceWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		// 404 (TeamNotFoundError) → cliexit.NotFound via MapStatus.
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}

		var body map[string]any
		if resp.JSON200 != nil {
			body = map[string]any(*resp.JSON200)
		}
		return writeTeamPerformance(cmd.OutOrStdout(), body)
	},
}

var teamCoordinationCmd = &cobra.Command{
	Use:   "coordination",
	Short: "Team coordination calendar and multi-poster boost metric",
	RunE: func(cmd *cobra.Command, args []string) error {
		// MarkFlagRequired guarantees a non-empty string here, but keep the
		// UUID parse defensive in case the user passes garbage.
		companyId, err := parseUUID(teamCoordCompanyId, "company id")
		if err != nil {
			return err
		}
		params := &client.GetTeamCoordinationParams{
			CompanyId: client.CompanyIdRequired(companyId),
		}
		if cmd.Flags().Changed("include-reposts") && !teamCoordIncludeReposts {
			params.IncludeReposts = ptr[client.IncludeReposts](false)
		}
		if cmd.Flags().Changed("only-reposts") && teamCoordOnlyReposts {
			params.OnlyReposts = ptr[client.OnlyReposts](true)
		}

		c, err := ensureClient()
		if err != nil {
			return err
		}
		resp, err := c.GetTeamCoordinationWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}

		var body map[string]any
		if resp.JSON200 != nil {
			body = map[string]any(*resp.JSON200)
		}
		return writeTeamCoordination(cmd.OutOrStdout(), body)
	},
}

var teamPostPerformanceCmd = &cobra.Command{
	Use:   "post-performance",
	Short: "Per-person post-performance dump (requires --person-id)",
	RunE: func(cmd *cobra.Command, args []string) error {
		personId, err := parseUUID(teamPostPersonId, "person id")
		if err != nil {
			return err
		}
		params := &client.GetPostPerformanceParams{
			PersonId: client.PersonIdRequired(personId),
		}
		if teamPostDateFrom != "" {
			d, err := parseDate(teamPostDateFrom, "date-from")
			if err != nil {
				return err
			}
			params.DateFrom = ptr[client.DateFrom](d)
		}
		if teamPostDateTo != "" {
			d, err := parseDate(teamPostDateTo, "date-to")
			if err != nil {
				return err
			}
			params.DateTo = ptr[client.DateTo](d)
		}
		if cmd.Flags().Changed("include-reposts") && !teamPostIncludeReposts {
			params.IncludeReposts = ptr[client.IncludeReposts](false)
		}
		// Note: backend does NOT honor onlyReposts here, so no flag is exposed.

		c, err := ensureClient()
		if err != nil {
			return err
		}
		resp, err := c.GetPostPerformanceWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}

		var body map[string]any
		if resp.JSON200 != nil {
			body = map[string]any(*resp.JSON200)
		}
		// Response is deeply nested (person + posts[] + stats); table-mode
		// flattening loses too much. Emit JSON unconditionally and let the
		// user explore with jq / ConvertFrom-Json.
		return render.WriteJSON(cmd.OutOrStdout(), body, flagCompact)
	},
}

// writeTeamPerformance renders the team performance response.
// Header line surfaces the company name (when present); rows = members sorted
// by totalPosts desc. Role/medianLikes are secondary so --compact keeps it tight.
func writeTeamPerformance(w io.Writer, body map[string]any) error {
	if resolveMode() == render.ModeJSON {
		return render.WriteJSON(w, body, flagCompact)
	}

	// Optional header: "Team: <company name>".
	if body != nil {
		if companyRaw, ok := body["company"]; ok && companyRaw != nil {
			if company, ok := companyRaw.(map[string]any); ok {
				if name := strOrDash(company, "name"); name != "—" {
					if _, err := fmt.Fprintf(w, "Team: %s\n", name); err != nil {
						return err
					}
				}
			}
		}
	}

	rows := extractRows(body, "members")
	sort.SliceStable(rows, func(i, j int) bool {
		return floatField(rows[i], "totalPosts") > floatField(rows[j], "totalPosts")
	})

	anyRows := make([]any, len(rows))
	for i, r := range rows {
		anyRows[i] = r
	}
	cols := []render.Column{
		{Header: "Name", Fmt: func(r any) string { return strOrDash(r, "fullName") }},
		{Header: "Role", Secondary: true, Fmt: func(r any) string { return strOrDash(r, "roleTitle") }},
		{Header: "Followers", Fmt: func(r any) string { return intOrDash(r, "followerCount") }},
		{Header: "Posts", Fmt: func(r any) string { return intOrDash(r, "totalPosts") }},
		{Header: "AvgLikes", Fmt: func(r any) string { return floatOrDash(r, "avgLikes") }},
		{Header: "MedianLikes", Secondary: true, Fmt: func(r any) string { return floatOrDash(r, "medianLikes") }},
		{Header: "Frequency", Fmt: func(r any) string { return floatOrDash(r, "postingFrequency") }},
		{Header: "TopCategory", Fmt: func(r any) string { return strOrDash(r, "topCategory") }},
	}
	return render.WriteTable(w, cols, anyRows, flagCompact)
}

// writeTeamCoordination renders the coordination calendar. Header shows the
// boost metric; rows are the top-10 days by totalLikes. Falls back to plain
// table when the metrics block is null (e.g. company has no posts).
func writeTeamCoordination(w io.Writer, body map[string]any) error {
	if resolveMode() == render.ModeJSON {
		return render.WriteJSON(w, body, flagCompact)
	}

	// Header from metrics.coordinationBoostPct.
	if body != nil {
		if metricsRaw, ok := body["metrics"]; ok && metricsRaw != nil {
			if metrics, ok := metricsRaw.(map[string]any); ok {
				boost := floatOrDash(metrics, "coordinationBoostPct")
				if _, err := fmt.Fprintf(w, "Coordination boost: %s%%\n", boost); err != nil {
					return err
				}
			}
		}
	}

	rows := extractRows(body, "postingCalendar")
	// Top 10 days by totalLikes descending.
	sort.SliceStable(rows, func(i, j int) bool {
		return floatField(rows[i], "totalLikes") > floatField(rows[j], "totalLikes")
	})
	if len(rows) > 10 {
		rows = rows[:10]
	}

	anyRows := make([]any, len(rows))
	for i, r := range rows {
		anyRows[i] = r
	}
	cols := []render.Column{
		{Header: "Date", Fmt: func(r any) string { return strOrDash(r, "date") }},
		{Header: "Posters", Fmt: func(r any) string {
			m, ok := r.(map[string]any)
			if !ok {
				return "—"
			}
			arr, ok := m["postersOnThisDay"].([]any)
			if !ok {
				return "—"
			}
			return render.FmtInt(len(arr))
		}},
		{Header: "TotalPosts", Fmt: func(r any) string { return intOrDash(r, "totalPosts") }},
		{Header: "TotalLikes", Fmt: func(r any) string { return intOrDash(r, "totalLikes") }},
	}
	return render.WriteTable(w, cols, anyRows, flagCompact)
}

