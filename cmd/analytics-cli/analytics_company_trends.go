package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/neelmajmudar/analytics-cli/internal/apiclient"
	"github.com/neelmajmudar/analytics-cli/internal/client"
	"github.com/neelmajmudar/analytics-cli/internal/render"
)

// Flag values for `analytics company-trends`. Per the matrix this endpoint
// only honors the multi-value `companyIds` and `personIds` — no singular
// fallbacks. `onlyReposts` is not honored either.
var (
	trendsCompanyIDs     string
	trendsPersonIDs      string
	trendsDateFrom       string
	trendsDateTo         string
	trendsAggregation    string
	trendsSource         string
	trendsIncludeReposts bool
)

func init() {
	f := analyticsCompanyTrendsCmd.Flags()
	f.StringVar(&trendsCompanyIDs, "company-ids", "",
		"comma-separated company UUIDs (this endpoint does NOT accept --company-id)")
	f.StringVar(&trendsPersonIDs, "person-ids", "",
		"comma-separated person UUIDs (this endpoint does NOT accept --person-id)")
	f.StringVar(&trendsDateFrom, "date-from", "", "inclusive lower bound (YYYY-MM-DD)")
	f.StringVar(&trendsDateTo, "date-to", "", "inclusive upper bound (YYYY-MM-DD)")
	f.StringVar(&trendsAggregation, "aggregation", "",
		"bucket: daily|weekly|monthly|quarterly (default monthly)")
	f.StringVar(&trendsSource, "source", "",
		"author source: company|people (default company)")
	f.BoolVar(&trendsIncludeReposts, "include-reposts", true,
		"include reposts (only sent when explicitly false)")

	analyticsCmd.AddCommand(analyticsCompanyTrendsCmd)
}

var analyticsCompanyTrendsCmd = &cobra.Command{
	Use:   "company-trends",
	Short: "Engagement trends bucketed over time (multi-ID inputs only)",
	RunE: func(cmd *cobra.Command, args []string) error {
		params := &client.GetCompanyTrendsParams{}

		if trendsCompanyIDs != "" {
			params.CompanyIds = ptr(client.CompanyIds(trendsCompanyIDs))
		}
		if trendsPersonIDs != "" {
			params.PersonIds = ptr(client.PersonIds(trendsPersonIDs))
		}
		if trendsDateFrom != "" {
			d, err := parseDate(trendsDateFrom, "date-from")
			if err != nil {
				return err
			}
			params.DateFrom = ptr(client.DateFrom(d))
		}
		if trendsDateTo != "" {
			d, err := parseDate(trendsDateTo, "date-to")
			if err != nil {
				return err
			}
			params.DateTo = ptr(client.DateTo(d))
		}
		if trendsAggregation != "" {
			v, err := validateEnum(strings.ToLower(trendsAggregation),
				func(s string) client.GetCompanyTrendsParamsAggregation {
					return client.GetCompanyTrendsParamsAggregation(s)
				}, "aggregation")
			if err != nil {
				return err
			}
			params.Aggregation = ptr(v)
		}
		if trendsSource != "" {
			v, err := validateEnum(strings.ToLower(trendsSource),
				func(s string) client.GetCompanyTrendsParamsSource {
					return client.GetCompanyTrendsParamsSource(s)
				}, "source")
			if err != nil {
				return err
			}
			params.Source = ptr(v)
		}
		if cmd.Flags().Changed("include-reposts") && !trendsIncludeReposts {
			v := client.IncludeReposts(false)
			params.IncludeReposts = &v
		}

		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetCompanyTrendsWithResponse(rootCtx(), params)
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

		// Like category over-time, company-trends is high-dimensional.
		// Table mode prints a one-line hint and emits the full JSON.
		if resolveMode() == render.ModeJSON {
			return render.WriteJSON(cmd.OutOrStdout(), body, flagCompact)
		}
		if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Use --json for full trend data."); err != nil {
			return err
		}
		return render.WriteJSON(cmd.OutOrStdout(), body, flagCompact)
	},
}
