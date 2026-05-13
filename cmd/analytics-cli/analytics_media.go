package main

import (
	"fmt"
	"io"
	"sort"

	"github.com/spf13/cobra"

	"github.com/neelmajmudar/analytics-cli/internal/apiclient"
	"github.com/neelmajmudar/analytics-cli/internal/client"
	"github.com/neelmajmudar/analytics-cli/internal/render"
)

// Flag values for the media leaves. Defined at package scope so Cobra can bind
// them once via init(); each RunE then consults cmd.Flags().Changed(...) for
// booleans so we only forward the flag when the user actually set it.
var (
	// media performance
	mediaPerfCompanyIds     string
	mediaPerfCompanyId      string
	mediaPerfPersonIds      string
	mediaPerfPersonId       string
	mediaPerfSource         string
	mediaPerfGranular       bool
	mediaPerfIncludeReposts bool
	mediaPerfOnlyReposts    bool

	// media over-time
	mediaOTCompanyIds     string
	mediaOTCompanyId      string
	mediaOTPersonIds      string
	mediaOTPersonId       string
	mediaOTSource         string
	mediaOTAggregation    string
	mediaOTIncludeReposts bool
	mediaOTOnlyReposts    bool
)

func init() {
	analyticsMediaCmd.AddCommand(mediaPerformanceCmd, mediaOverTimeCmd)

	// performance
	pf := mediaPerformanceCmd.Flags()
	pf.StringVar(&mediaPerfCompanyIds, "company-ids", "", "comma-separated company UUIDs (wins over --company-id)")
	pf.StringVar(&mediaPerfCompanyId, "company-id", "", "single company UUID")
	pf.StringVar(&mediaPerfPersonIds, "person-ids", "", "comma-separated person UUIDs (wins over --person-id; overrides --source)")
	pf.StringVar(&mediaPerfPersonId, "person-id", "", "single person UUID")
	pf.StringVar(&mediaPerfSource, "source", "", "restrict to company- or person-authored posts (company|people); ignored when --person-ids is set")
	pf.BoolVar(&mediaPerfGranular, "granular", false, "granular per-media-type breakdown (default off — collapses to text_only/image/video/other)")
	pf.BoolVar(&mediaPerfIncludeReposts, "include-reposts", true, "include reposts (default true; pass --include-reposts=false to exclude)")
	pf.BoolVar(&mediaPerfOnlyReposts, "only-reposts", false, "restrict to reposts only (wins over --include-reposts=false)")

	// over-time
	otf := mediaOverTimeCmd.Flags()
	otf.StringVar(&mediaOTCompanyIds, "company-ids", "", "comma-separated company UUIDs (wins over --company-id)")
	otf.StringVar(&mediaOTCompanyId, "company-id", "", "single company UUID")
	otf.StringVar(&mediaOTPersonIds, "person-ids", "", "comma-separated person UUIDs (wins over --person-id; overrides --source)")
	otf.StringVar(&mediaOTPersonId, "person-id", "", "single person UUID")
	otf.StringVar(&mediaOTSource, "source", "", "restrict to company- or person-authored posts (company|people); ignored when --person-ids is set")
	otf.StringVar(&mediaOTAggregation, "aggregation", "", "time bucket (daily|weekly|monthly|quarterly); backend default daily")
	otf.BoolVar(&mediaOTIncludeReposts, "include-reposts", true, "include reposts (default true; pass --include-reposts=false to exclude)")
	otf.BoolVar(&mediaOTOnlyReposts, "only-reposts", false, "restrict to reposts only (wins over --include-reposts=false)")
}

var mediaPerformanceCmd = &cobra.Command{
	Use:   "performance",
	Short: "Performance metrics broken down by media type",
	RunE: func(cmd *cobra.Command, args []string) error {
		params := &client.GetMediaTypePerformanceParams{}

		if mediaPerfCompanyIds != "" {
			params.CompanyIds = ptr[client.CompanyIds](mediaPerfCompanyIds)
		}
		if mediaPerfCompanyId != "" {
			id, err := parseUUID(mediaPerfCompanyId, "company id")
			if err != nil {
				return err
			}
			params.CompanyId = ptr[client.CompanyId](id)
		}
		if mediaPerfPersonIds != "" {
			params.PersonIds = ptr[client.PersonIds](mediaPerfPersonIds)
		}
		if mediaPerfPersonId != "" {
			id, err := parseUUID(mediaPerfPersonId, "person id")
			if err != nil {
				return err
			}
			params.PersonId = ptr[client.PersonId](id)
		}
		if mediaPerfSource != "" {
			v, err := validateEnum(mediaPerfSource,
				func(s string) client.GetMediaTypePerformanceParamsSource {
					return client.GetMediaTypePerformanceParamsSource(s)
				}, "source")
			if err != nil {
				return err
			}
			params.Source = ptr(v)
		}
		// Granular is a server-side switch; only forward when the user actually
		// passed it so we don't override the default with a redundant `false`.
		if cmd.Flags().Changed("granular") {
			params.Granular = ptr[client.Granular](mediaPerfGranular)
		}
		if cmd.Flags().Changed("include-reposts") && !mediaPerfIncludeReposts {
			params.IncludeReposts = ptr[client.IncludeReposts](false)
		}
		if cmd.Flags().Changed("only-reposts") && mediaPerfOnlyReposts {
			params.OnlyReposts = ptr[client.OnlyReposts](true)
		}

		c, err := ensureClient()
		if err != nil {
			return err
		}
		resp, err := c.GetMediaTypePerformanceWithResponse(rootCtx(), params)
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
		return writeMediaPerformance(cmd.OutOrStdout(), body)
	},
}

var mediaOverTimeCmd = &cobra.Command{
	Use:   "over-time",
	Short: "Media-type mix over time (per bucket)",
	RunE: func(cmd *cobra.Command, args []string) error {
		params := &client.GetMediaTypeOverTimeParams{}

		if mediaOTCompanyIds != "" {
			params.CompanyIds = ptr[client.CompanyIds](mediaOTCompanyIds)
		}
		if mediaOTCompanyId != "" {
			id, err := parseUUID(mediaOTCompanyId, "company id")
			if err != nil {
				return err
			}
			params.CompanyId = ptr[client.CompanyId](id)
		}
		if mediaOTPersonIds != "" {
			params.PersonIds = ptr[client.PersonIds](mediaOTPersonIds)
		}
		if mediaOTPersonId != "" {
			id, err := parseUUID(mediaOTPersonId, "person id")
			if err != nil {
				return err
			}
			params.PersonId = ptr[client.PersonId](id)
		}
		if mediaOTSource != "" {
			v, err := validateEnum(mediaOTSource,
				func(s string) client.GetMediaTypeOverTimeParamsSource {
					return client.GetMediaTypeOverTimeParamsSource(s)
				}, "source")
			if err != nil {
				return err
			}
			params.Source = ptr(v)
		}
		if mediaOTAggregation != "" {
			v, err := validateEnum(mediaOTAggregation,
				func(s string) client.GetMediaTypeOverTimeParamsAggregation {
					return client.GetMediaTypeOverTimeParamsAggregation(s)
				}, "aggregation")
			if err != nil {
				return err
			}
			params.Aggregation = ptr(v)
		}
		if cmd.Flags().Changed("include-reposts") && !mediaOTIncludeReposts {
			params.IncludeReposts = ptr[client.IncludeReposts](false)
		}
		if cmd.Flags().Changed("only-reposts") && mediaOTOnlyReposts {
			params.OnlyReposts = ptr[client.OnlyReposts](true)
		}

		c, err := ensureClient()
		if err != nil {
			return err
		}
		resp, err := c.GetMediaTypeOverTimeWithResponse(rootCtx(), params)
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

		// over-time payload is high-dimensional (periods × media types) and
		// doesn't tabulate cleanly. Always emit JSON; nudge users who landed
		// in table mode toward --json so they know it's the expected path.
		if resolveMode() == render.ModeTable {
			if _, err := fmt.Fprintln(cmd.OutOrStdout(),
				"media over-time is high-dimensional; rendering as JSON. Use --json to suppress this hint."); err != nil {
				return err
			}
		}
		return render.WriteJSON(cmd.OutOrStdout(), body, flagCompact)
	},
}

// writeMediaPerformance renders the typed media-type performance response.
// rows = body["mediaTypes"]; headline metric is robustAvgEngagement (sorted
// desc). avgLikes/avgComments are secondary so --compact keeps the table tight.
func writeMediaPerformance(w io.Writer, body map[string]any) error {
	rows := extractRows(body, "mediaTypes")

	// Sort by robustAvgEngagement desc; nils fall to the bottom.
	sort.SliceStable(rows, func(i, j int) bool {
		return floatField(rows[i], "robustAvgEngagement") > floatField(rows[j], "robustAvgEngagement")
	})

	if resolveMode() == render.ModeJSON {
		return render.WriteJSON(w, body, flagCompact)
	}

	anyRows := make([]any, len(rows))
	for i, r := range rows {
		anyRows[i] = r
	}
	cols := []render.Column{
		{Header: "Key", Fmt: func(r any) string { return strOrDash(r, "key") }},
		{Header: "Label", Fmt: func(r any) string { return strOrDash(r, "label") }},
		{Header: "Posts", Fmt: func(r any) string { return intOrDash(r, "totalPosts") }},
		{Header: "AvgEngagement", Fmt: func(r any) string { return floatOrDash(r, "avgEngagement") }},
		{Header: "RobustAvgEngagement", Fmt: func(r any) string { return floatOrDash(r, "robustAvgEngagement") }},
		{Header: "MedianEngagement", Fmt: func(r any) string { return floatOrDash(r, "medianEngagement") }},
		{Header: "AvgLikes", Secondary: true, Fmt: func(r any) string { return floatOrDash(r, "avgLikes") }},
		{Header: "AvgComments", Secondary: true, Fmt: func(r any) string { return floatOrDash(r, "avgComments") }},
	}
	return render.WriteTable(w, cols, anyRows, flagCompact)
}

