package main

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/neelmajmudar/analytics-cli/internal/apiclient"
	"github.com/neelmajmudar/analytics-cli/internal/client"
	"github.com/neelmajmudar/analytics-cli/internal/render"
)

// Flag values for `analytics cadence hourly`.
var (
	cadHourlyCompanyID      string
	cadHourlyCompanyIDs     string
	cadHourlyPersonID       string
	cadHourlyPersonIDs      string
	cadHourlySource         string
	cadHourlyTimezone       string
	cadHourlyIncludeReposts bool
	cadHourlyOnlyReposts    bool
)

// Flag values for `analytics cadence day-of-week`.
var (
	cadDOWCompanyID      string
	cadDOWCompanyIDs     string
	cadDOWPersonID       string
	cadDOWPersonIDs      string
	cadDOWSource         string
	cadDOWTimezone       string
	cadDOWIncludeReposts bool
	cadDOWOnlyReposts    bool
)

// Flag values for `analytics cadence monthly`. Note: no companyIds, no
// timezone, no onlyReposts — backend silently ignores them.
var (
	cadMonthCompanyID      string
	cadMonthPersonID       string
	cadMonthPersonIDs      string
	cadMonthSource         string
	cadMonthIncludeReposts bool
)

func init() {
	// hourly
	h := cadenceHourlyCmd.Flags()
	h.StringVar(&cadHourlyCompanyID, "company-id", "", "single company UUID (loses to --company-ids)")
	h.StringVar(&cadHourlyCompanyIDs, "company-ids", "", "comma-separated company UUIDs (wins over --company-id)")
	h.StringVar(&cadHourlyPersonID, "person-id", "", "single person UUID (loses to --person-ids)")
	h.StringVar(&cadHourlyPersonIDs, "person-ids", "", "comma-separated person UUIDs (wins over --person-id)")
	h.StringVar(&cadHourlySource, "source", "", "author source: company|people")
	h.StringVar(&cadHourlyTimezone, "timezone", "", "IANA timezone (default UTC server-side)")
	h.BoolVar(&cadHourlyIncludeReposts, "include-reposts", true, "include reposts (only sent when explicitly false)")
	h.BoolVar(&cadHourlyOnlyReposts, "only-reposts", false, "restrict to reposts (only sent when true)")

	// day-of-week
	d := cadenceDayOfWeekCmd.Flags()
	d.StringVar(&cadDOWCompanyID, "company-id", "", "single company UUID (loses to --company-ids)")
	d.StringVar(&cadDOWCompanyIDs, "company-ids", "", "comma-separated company UUIDs (wins over --company-id)")
	d.StringVar(&cadDOWPersonID, "person-id", "", "single person UUID (loses to --person-ids)")
	d.StringVar(&cadDOWPersonIDs, "person-ids", "", "comma-separated person UUIDs (wins over --person-id)")
	d.StringVar(&cadDOWSource, "source", "", "author source: company|people")
	d.StringVar(&cadDOWTimezone, "timezone", "", "IANA timezone (default UTC server-side)")
	d.BoolVar(&cadDOWIncludeReposts, "include-reposts", true, "include reposts (only sent when explicitly false)")
	d.BoolVar(&cadDOWOnlyReposts, "only-reposts", false, "restrict to reposts (only sent when true)")

	// monthly — intentionally narrow flag surface
	m := cadenceMonthlyCmd.Flags()
	m.StringVar(&cadMonthCompanyID, "company-id", "", "single company UUID (this endpoint does NOT accept --company-ids)")
	m.StringVar(&cadMonthPersonID, "person-id", "", "single person UUID (loses to --person-ids)")
	m.StringVar(&cadMonthPersonIDs, "person-ids", "", "comma-separated person UUIDs (wins over --person-id)")
	m.StringVar(&cadMonthSource, "source", "", "author source: company|people")
	m.BoolVar(&cadMonthIncludeReposts, "include-reposts", true, "include reposts (only sent when explicitly false)")

	analyticsCadenceCmd.AddCommand(cadenceHourlyCmd, cadenceDayOfWeekCmd, cadenceMonthlyCmd)
}

var cadenceHourlyCmd = &cobra.Command{
	Use:   "hourly",
	Short: "Posts grouped by day-of-week × hour-of-day buckets",
	RunE: func(cmd *cobra.Command, args []string) error {
		params := &client.GetCadenceHourlyParams{}

		if cadHourlyCompanyIDs != "" {
			params.CompanyIds = ptr(client.CompanyIds(cadHourlyCompanyIDs))
		}
		if cadHourlyCompanyID != "" {
			id, err := parseUUID(cadHourlyCompanyID, "company id")
			if err != nil {
				return err
			}
			params.CompanyId = ptr(client.CompanyId(id))
		}
		if cadHourlyPersonIDs != "" {
			params.PersonIds = ptr(client.PersonIds(cadHourlyPersonIDs))
		}
		if cadHourlyPersonID != "" {
			id, err := parseUUID(cadHourlyPersonID, "person id")
			if err != nil {
				return err
			}
			params.PersonId = ptr(client.PersonId(id))
		}
		if cadHourlySource != "" {
			v, err := validateEnum(strings.ToLower(cadHourlySource),
				func(s string) client.GetCadenceHourlyParamsSource {
					return client.GetCadenceHourlyParamsSource(s)
				}, "source")
			if err != nil {
				return err
			}
			params.Source = ptr(v)
		}
		if cadHourlyTimezone != "" {
			params.Timezone = ptr(client.Timezone(cadHourlyTimezone))
		}
		if cmd.Flags().Changed("include-reposts") && !cadHourlyIncludeReposts {
			v := client.IncludeReposts(false)
			params.IncludeReposts = &v
		}
		if cadHourlyOnlyReposts {
			v := client.OnlyReposts(true)
			params.OnlyReposts = &v
		}

		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetCadenceHourlyWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}

		// Cadence-hourly's JSON200 is map[string]interface{} (permissive shell),
		// so we can cast directly and avoid a redundant second decode.
		body := map[string]any{}
		if resp.JSON200 != nil {
			body = map[string]any(*resp.JSON200)
		} else if len(resp.Body) > 0 {
			_ = json.Unmarshal(resp.Body, &body)
		}

		if resolveMode() == render.ModeJSON {
			return render.WriteJSON(cmd.OutOrStdout(), body, flagCompact)
		}
		return writeCadenceHourlyTable(cmd, body)
	},
}

// writeCadenceHourlyTable extracts cells from `buckets` (or `cells`) and
// displays the top 10 by avgEngagement. JSON mode emits the full structure.
func writeCadenceHourlyTable(cmd *cobra.Command, body map[string]any) error {
	cells := extractHourlyCells(body)
	sort.SliceStable(cells, func(i, j int) bool {
		return floatField(cells[i], "avgEngagement") > floatField(cells[j], "avgEngagement")
	})
	if len(cells) > 10 {
		cells = cells[:10]
	}

	rows := make([]any, len(cells))
	for i, c := range cells {
		rows[i] = c
	}
	cols := []render.Column{
		{Header: "Day", Fmt: func(r any) string {
			if name := strOrDash(r, "dayName"); name != "—" {
				return name
			}
			return intOrDash(r, "day")
		}},
		{Header: "Hour", Fmt: func(r any) string { return intOrDash(r, "hour") }},
		{Header: "Posts", Fmt: func(r any) string { return intOrDash(r, "count") }},
		{Header: "AvgEngagement", Fmt: func(r any) string { return floatOrDash(r, "avgEngagement") }},
		{Header: "RobustAvgEngagement", Secondary: true, Fmt: func(r any) string { return floatOrDash(r, "robustAvgEngagement") }},
		{Header: "MedianEngagement", Secondary: true, Fmt: func(r any) string { return floatOrDash(r, "medianEngagement") }},
	}
	return render.WriteTableWithFootnote(cmd.OutOrStdout(), cols, rows, flagCompact,
		"Showing top 10 day×hour buckets by avgEngagement. Use --json for the full heatmap.")
}

// extractHourlyCells walks the response looking for any common shape that
// holds per-bucket entries. The endpoint is permissive, so we try a few keys.
func extractHourlyCells(body map[string]any) []map[string]any {
	for _, key := range []string{"cells", "buckets", "data", "hourly"} {
		if arr, ok := body[key].([]any); ok {
			out := make([]map[string]any, 0, len(arr))
			for _, item := range arr {
				if m, ok := item.(map[string]any); ok {
					out = append(out, m)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	return nil
}

var cadenceDayOfWeekCmd = &cobra.Command{
	Use:   "day-of-week",
	Short: "Posts grouped by day-of-week",
	RunE: func(cmd *cobra.Command, args []string) error {
		params := &client.GetCadenceDayOfWeekParams{}

		if cadDOWCompanyIDs != "" {
			params.CompanyIds = ptr(client.CompanyIds(cadDOWCompanyIDs))
		}
		if cadDOWCompanyID != "" {
			id, err := parseUUID(cadDOWCompanyID, "company id")
			if err != nil {
				return err
			}
			params.CompanyId = ptr(client.CompanyId(id))
		}
		if cadDOWPersonIDs != "" {
			params.PersonIds = ptr(client.PersonIds(cadDOWPersonIDs))
		}
		if cadDOWPersonID != "" {
			id, err := parseUUID(cadDOWPersonID, "person id")
			if err != nil {
				return err
			}
			params.PersonId = ptr(client.PersonId(id))
		}
		if cadDOWSource != "" {
			v, err := validateEnum(strings.ToLower(cadDOWSource),
				func(s string) client.GetCadenceDayOfWeekParamsSource {
					return client.GetCadenceDayOfWeekParamsSource(s)
				}, "source")
			if err != nil {
				return err
			}
			params.Source = ptr(v)
		}
		if cadDOWTimezone != "" {
			params.Timezone = ptr(client.Timezone(cadDOWTimezone))
		}
		if cmd.Flags().Changed("include-reposts") && !cadDOWIncludeReposts {
			v := client.IncludeReposts(false)
			params.IncludeReposts = &v
		}
		if cadDOWOnlyReposts {
			v := client.OnlyReposts(true)
			params.OnlyReposts = &v
		}

		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetCadenceDayOfWeekWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}

		// Decode raw body to map[string]any so rendering works regardless of
		// AdditionalProperties placement in the generated type.
		body := map[string]any{}
		if len(resp.Body) > 0 {
			_ = json.Unmarshal(resp.Body, &body)
		}

		if resolveMode() == render.ModeJSON {
			return render.WriteJSON(cmd.OutOrStdout(), body, flagCompact)
		}
		return writeCadenceDOWTable(cmd, body)
	},
}

func writeCadenceDOWTable(cmd *cobra.Command, body map[string]any) error {
	// Identify the "best day" once so the column can mark it.
	bestDayIdx := -1
	var bestEng float64
	days := extractRows(body, "days")
	for i, d := range days {
		eng := floatField(d, "avgEngagement")
		if i == 0 || eng > bestEng {
			bestEng = eng
			bestDayIdx = i
		}
	}

	rows := make([]any, len(days))
	for i, d := range days {
		// Stamp a per-row best flag — cleaner than threading the index into
		// every Fmt closure.
		copy := map[string]any{}
		for k, v := range d {
			copy[k] = v
		}
		copy["__best"] = i == bestDayIdx
		rows[i] = copy
	}
	cols := []render.Column{
		{Header: "Day", Fmt: func(r any) string {
			if name := strOrDash(r, "dayName"); name != "—" {
				return name
			}
			return intOrDash(r, "day")
		}},
		{Header: "Posts", Fmt: func(r any) string { return intOrDash(r, "count") }},
		{Header: "AvgEngagement", Fmt: func(r any) string { return floatOrDash(r, "avgEngagement") }},
		{Header: "BestDay", Fmt: func(r any) string {
			m, ok := r.(map[string]any)
			if !ok {
				return ""
			}
			if b, _ := m["__best"].(bool); b {
				return "*"
			}
			return ""
		}},
	}
	return render.WriteTable(cmd.OutOrStdout(), cols, rows, flagCompact)
}

var cadenceMonthlyCmd = &cobra.Command{
	Use:   "monthly",
	Short: "Posts grouped by month (singular --company-id only)",
	RunE: func(cmd *cobra.Command, args []string) error {
		params := &client.GetCadenceMonthlyParams{}

		// IMPORTANT: cadence-monthly only honors singular `companyId`. We
		// intentionally do not expose `--company-ids` here.
		if cadMonthCompanyID != "" {
			id, err := parseUUID(cadMonthCompanyID, "company id")
			if err != nil {
				return err
			}
			params.CompanyId = ptr(client.CompanyId(id))
		}
		if cadMonthPersonIDs != "" {
			params.PersonIds = ptr(client.PersonIds(cadMonthPersonIDs))
		}
		if cadMonthPersonID != "" {
			id, err := parseUUID(cadMonthPersonID, "person id")
			if err != nil {
				return err
			}
			params.PersonId = ptr(client.PersonId(id))
		}
		if cadMonthSource != "" {
			v, err := validateEnum(strings.ToLower(cadMonthSource),
				func(s string) client.GetCadenceMonthlyParamsSource {
					return client.GetCadenceMonthlyParamsSource(s)
				}, "source")
			if err != nil {
				return err
			}
			params.Source = ptr(v)
		}
		if cmd.Flags().Changed("include-reposts") && !cadMonthIncludeReposts {
			v := client.IncludeReposts(false)
			params.IncludeReposts = &v
		}

		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetCadenceMonthlyWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}

		body := map[string]any{}
		if len(resp.Body) > 0 {
			_ = json.Unmarshal(resp.Body, &body)
		}

		if resolveMode() == render.ModeJSON {
			return render.WriteJSON(cmd.OutOrStdout(), body, flagCompact)
		}
		return writeCadenceMonthlyTable(cmd, body)
	},
}

func writeCadenceMonthlyTable(cmd *cobra.Command, body map[string]any) error {
	months := extractRows(body, "months")
	rows := make([]any, len(months))
	for i, m := range months {
		rows[i] = m
	}
	cols := []render.Column{
		{Header: "Month", Fmt: func(r any) string { return strOrDash(r, "month") }},
		{Header: "Posts", Fmt: func(r any) string { return intOrDash(r, "count") }},
		{Header: "AvgLikes", Fmt: func(r any) string { return floatOrDash(r, "avgLikes") }},
		{Header: "PostsPerWeek", Secondary: true, Fmt: func(r any) string { return floatOrDash(r, "postsPerWeek") }},
	}
	return render.WriteTable(cmd.OutOrStdout(), cols, rows, flagCompact)
}
