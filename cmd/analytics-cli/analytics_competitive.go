package main

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/neelmajmudar/analytics-cli/internal/apiclient"
	"github.com/neelmajmudar/analytics-cli/internal/client"
	"github.com/neelmajmudar/analytics-cli/internal/render"
)

// Shared flag values for the 6 `analytics competitive` leaves. Cobra populates
// these per-process; each leaf reads them inside its RunE. Flag values are
// scoped per-command via dedicated vars to avoid cross-command leakage.
var (
	// best-time-to-post
	cmpBTTPPrimary        string
	cmpBTTPCompetitors    string
	cmpBTTPIncludeReposts bool
	cmpBTTPOnlyReposts    bool

	// content-gaps
	cmpCGPrimary        string
	cmpCGCompetitors    string
	cmpCGIncludeReposts bool
	cmpCGOnlyReposts    bool

	// engagement-rates
	cmpERPrimary        string
	cmpERCompetitors    string
	cmpERIncludeReposts bool
	cmpEROnlyReposts    bool

	// frequency-velocity
	cmpFVPrimary        string
	cmpFVCompetitors    string
	cmpFVIncludeReposts bool
	cmpFVOnlyReposts    bool

	// share-of-voice
	cmpSOVPrimary        string
	cmpSOVCompetitors    string
	cmpSOVIncludeReposts bool
	cmpSOVOnlyReposts    bool

	// team-coordination-boost
	cmpTCBPrimary             string
	cmpTCBCompetitors         string
	cmpTCBIncludeReposts      bool
	cmpTCBOnlyReposts         bool
	cmpTCBTeamMemberOverrides string
)

func init() {
	bindCompetitiveFlags(competitiveBestTimeToPostCmd, &cmpBTTPPrimary, &cmpBTTPCompetitors, &cmpBTTPIncludeReposts, &cmpBTTPOnlyReposts)
	bindCompetitiveFlags(competitiveContentGapsCmd, &cmpCGPrimary, &cmpCGCompetitors, &cmpCGIncludeReposts, &cmpCGOnlyReposts)
	bindCompetitiveFlags(competitiveEngagementRatesCmd, &cmpERPrimary, &cmpERCompetitors, &cmpERIncludeReposts, &cmpEROnlyReposts)
	bindCompetitiveFlags(competitiveFrequencyVelocityCmd, &cmpFVPrimary, &cmpFVCompetitors, &cmpFVIncludeReposts, &cmpFVOnlyReposts)
	bindCompetitiveFlags(competitiveShareOfVoiceCmd, &cmpSOVPrimary, &cmpSOVCompetitors, &cmpSOVIncludeReposts, &cmpSOVOnlyReposts)
	bindCompetitiveFlags(competitiveTeamCoordinationBoostCmd, &cmpTCBPrimary, &cmpTCBCompetitors, &cmpTCBIncludeReposts, &cmpTCBOnlyReposts)
	competitiveTeamCoordinationBoostCmd.Flags().StringVar(&cmpTCBTeamMemberOverrides, "team-member-overrides", "",
		"JSON-encoded Record<string, string[]> mapping companyId to personIds[] (passed through as-is)")

	analyticsCompetitiveCmd.AddCommand(
		competitiveBestTimeToPostCmd,
		competitiveContentGapsCmd,
		competitiveEngagementRatesCmd,
		competitiveFrequencyVelocityCmd,
		competitiveShareOfVoiceCmd,
		competitiveTeamCoordinationBoostCmd,
	)
}

// bindCompetitiveFlags wires the shared 4-flag set onto cmd. Defaults match the
// backend (`includeReposts=true`, `onlyReposts=false`); the RunE bodies inspect
// `cmd.Flags().Changed(...)` to decide whether to forward the optional flags.
// MarkFlagRequired enforces both `--primary-company-id` and `--competitor-ids`.
func bindCompetitiveFlags(cmd *cobra.Command, primary, competitors *string, includeReposts, onlyReposts *bool) {
	cmd.Flags().StringVar(primary, "primary-company-id", "", "primary company UUID (required)")
	cmd.Flags().StringVar(competitors, "competitor-ids", "", "comma-separated competitor company UUIDs (required)")
	cmd.Flags().BoolVar(includeReposts, "include-reposts", true, "include repost rows (default true; only emitted when explicitly set to false)")
	cmd.Flags().BoolVar(onlyReposts, "only-reposts", false, "restrict to repost rows only (wins over --include-reposts=false; only emitted when explicitly set)")
	_ = cmd.MarkFlagRequired("primary-company-id")
	_ = cmd.MarkFlagRequired("competitor-ids")
}

// competitiveCommon resolves the shared required + optional flag set into a
// struct the per-endpoint params builders can splat into the generated
// param types. Each caller's params struct has the same four fields, so we
// keep the parsing in one place.
type competitiveCommon struct {
	PrimaryCompanyId client.PrimaryCompanyId
	CompetitorIds   client.CompetitorIds
	IncludeReposts  *client.IncludeReposts
	OnlyReposts     *client.OnlyReposts
}

// parseCompetitiveCommon parses the shared flags from cmd. The competitor-ids
// string is passed through unchanged (the backend's `parseIdList` handles
// trimming and empty segments).
func parseCompetitiveCommon(cmd *cobra.Command, primary, competitors string, includeReposts, onlyReposts bool) (competitiveCommon, error) {
	pid, err := parseUUID(primary, "primary-company-id")
	if err != nil {
		return competitiveCommon{}, err
	}
	out := competitiveCommon{
		PrimaryCompanyId: client.PrimaryCompanyId(pid),
		CompetitorIds:   client.CompetitorIds(competitors),
	}
	// Only forward the optional repost flags when the user explicitly set them,
	// matching the backend defaults (`includeReposts=true`, `onlyReposts=false`).
	if cmd.Flags().Changed("include-reposts") && !includeReposts {
		v := client.IncludeReposts(false)
		out.IncludeReposts = &v
	}
	if cmd.Flags().Changed("only-reposts") && onlyReposts {
		v := client.OnlyReposts(true)
		out.OnlyReposts = &v
	}
	return out, nil
}

// --- best-time-to-post ----------------------------------------------------

var competitiveBestTimeToPostCmd = &cobra.Command{
	Use:   "best-time-to-post",
	Short: "Best-time-to-post analysis vs competitors",
	RunE: func(cmd *cobra.Command, args []string) error {
		common, err := parseCompetitiveCommon(cmd, cmpBTTPPrimary, cmpBTTPCompetitors, cmpBTTPIncludeReposts, cmpBTTPOnlyReposts)
		if err != nil {
			return err
		}
		params := &client.GetCompetitiveBestTimeToPostParams{
			PrimaryCompanyId: common.PrimaryCompanyId,
			CompetitorIds:    common.CompetitorIds,
			IncludeReposts:   common.IncludeReposts,
			OnlyReposts:      common.OnlyReposts,
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetCompetitiveBestTimeToPostWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}
		return writeCompetitiveJSONOrPlaceholder(cmd.OutOrStdout(), "best-time-to-post", resp.JSON200)
	},
}

// --- content-gaps ---------------------------------------------------------

var competitiveContentGapsCmd = &cobra.Command{
	Use:   "content-gaps",
	Short: "Content-gap analysis vs competitors",
	RunE: func(cmd *cobra.Command, args []string) error {
		common, err := parseCompetitiveCommon(cmd, cmpCGPrimary, cmpCGCompetitors, cmpCGIncludeReposts, cmpCGOnlyReposts)
		if err != nil {
			return err
		}
		params := &client.GetCompetitiveContentGapsParams{
			PrimaryCompanyId: common.PrimaryCompanyId,
			CompetitorIds:    common.CompetitorIds,
			IncludeReposts:   common.IncludeReposts,
			OnlyReposts:      common.OnlyReposts,
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetCompetitiveContentGapsWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}
		return writeCompetitiveJSONOrPlaceholder(cmd.OutOrStdout(), "content-gaps", resp.JSON200)
	},
}

// --- engagement-rates (tabulatable) ---------------------------------------

var competitiveEngagementRatesCmd = &cobra.Command{
	Use:   "engagement-rates",
	Short: "Engagement-rate comparison vs competitors",
	RunE: func(cmd *cobra.Command, args []string) error {
		common, err := parseCompetitiveCommon(cmd, cmpERPrimary, cmpERCompetitors, cmpERIncludeReposts, cmpEROnlyReposts)
		if err != nil {
			return err
		}
		params := &client.GetCompetitiveEngagementRatesParams{
			PrimaryCompanyId: common.PrimaryCompanyId,
			CompetitorIds:    common.CompetitorIds,
			IncludeReposts:   common.IncludeReposts,
			OnlyReposts:      common.OnlyReposts,
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetCompetitiveEngagementRatesWithResponse(rootCtx(), params)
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
		return writeCompetitiveEngagementRates(cmd.OutOrStdout(), body)
	},
}

// --- frequency-velocity ---------------------------------------------------

var competitiveFrequencyVelocityCmd = &cobra.Command{
	Use:   "frequency-velocity",
	Short: "Posting frequency and velocity vs competitors",
	RunE: func(cmd *cobra.Command, args []string) error {
		common, err := parseCompetitiveCommon(cmd, cmpFVPrimary, cmpFVCompetitors, cmpFVIncludeReposts, cmpFVOnlyReposts)
		if err != nil {
			return err
		}
		params := &client.GetCompetitiveFrequencyVelocityParams{
			PrimaryCompanyId: common.PrimaryCompanyId,
			CompetitorIds:    common.CompetitorIds,
			IncludeReposts:   common.IncludeReposts,
			OnlyReposts:      common.OnlyReposts,
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetCompetitiveFrequencyVelocityWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}
		return writeCompetitiveJSONOrPlaceholder(cmd.OutOrStdout(), "frequency-velocity", resp.JSON200)
	},
}

// --- share-of-voice (tabulatable) -----------------------------------------

var competitiveShareOfVoiceCmd = &cobra.Command{
	Use:   "share-of-voice",
	Short: "Share-of-voice comparison vs competitors",
	RunE: func(cmd *cobra.Command, args []string) error {
		common, err := parseCompetitiveCommon(cmd, cmpSOVPrimary, cmpSOVCompetitors, cmpSOVIncludeReposts, cmpSOVOnlyReposts)
		if err != nil {
			return err
		}
		params := &client.GetCompetitiveShareOfVoiceParams{
			PrimaryCompanyId: common.PrimaryCompanyId,
			CompetitorIds:    common.CompetitorIds,
			IncludeReposts:   common.IncludeReposts,
			OnlyReposts:      common.OnlyReposts,
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetCompetitiveShareOfVoiceWithResponse(rootCtx(), params)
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
		return writeCompetitiveShareOfVoice(cmd.OutOrStdout(), body)
	},
}

// --- team-coordination-boost ----------------------------------------------

var competitiveTeamCoordinationBoostCmd = &cobra.Command{
	Use:   "team-coordination-boost",
	Short: "Team-coordination boost vs competitors (with optional team member overrides)",
	RunE: func(cmd *cobra.Command, args []string) error {
		common, err := parseCompetitiveCommon(cmd, cmpTCBPrimary, cmpTCBCompetitors, cmpTCBIncludeReposts, cmpTCBOnlyReposts)
		if err != nil {
			return err
		}
		params := &client.GetCompetitiveTeamCoordinationBoostParams{
			PrimaryCompanyId: common.PrimaryCompanyId,
			CompetitorIds:    common.CompetitorIds,
			IncludeReposts:   common.IncludeReposts,
			OnlyReposts:      common.OnlyReposts,
		}
		// Pass team-member-overrides through verbatim; the backend validates the
		// JSON envelope and returns 400 on parse failure.
		if cmd.Flags().Changed("team-member-overrides") && cmpTCBTeamMemberOverrides != "" {
			v := client.TeamMemberOverrides(cmpTCBTeamMemberOverrides)
			params.TeamMemberOverrides = &v
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetCompetitiveTeamCoordinationBoostWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}
		return writeCompetitiveJSONOrPlaceholder(cmd.OutOrStdout(), "team-coordination-boost", resp.JSON200)
	},
}

// writeCompetitiveJSONOrPlaceholder emits JSON always, but in table mode also
// prints a hint line guiding the user toward --json for the full response.
// The competitive payloads are nested objects (companies + competitorAggregate +
// per-row arrays) that don't tabulate at the top level for these endpoints.
func writeCompetitiveJSONOrPlaceholder(w io.Writer, name string, jsonBody *map[string]interface{}) error {
	var body map[string]any
	if jsonBody != nil {
		body = map[string]any(*jsonBody)
	}
	if resolveMode() == render.ModeTable {
		if _, err := fmt.Fprintf(w, "%s — use --json for the full response\n", name); err != nil {
			return err
		}
	}
	return render.WriteJSON(w, body, flagCompact)
}

// writeCompetitiveEngagementRates renders the `companies` array at the top
// level when in table mode; the primary company is flagged via the IsPrimary
// secondary column. JSON mode emits the full nested response.
func writeCompetitiveEngagementRates(w io.Writer, body map[string]any) error {
	if resolveMode() == render.ModeJSON {
		return render.WriteJSON(w, body, flagCompact)
	}
	rows := extractCompanyRows(body)
	cols := []render.Column{
		{Header: "Name", Fmt: func(r any) string { return strOrDash(r, "name") }},
		{Header: "IsPrimary", Secondary: true, Fmt: func(r any) string { return boolMarker(r, "isPrimary") }},
		{Header: "Posts", Fmt: func(r any) string { return intOrDash(r, "posts") }},
		{Header: "AvgEngagement", Fmt: func(r any) string { return floatOrDash(r, "avgEngagement") }},
		// Competitive responses don't carry a robustAvg; reuse avgEngagement so
		// the column remains meaningful per the param-matrix note.
		{Header: "RobustOrAvgEng", Fmt: func(r any) string { return floatOrDash(r, "avgEngagement") }},
		{Header: "AvgLikesPerFollower", Fmt: func(r any) string { return floatOrDash(r, "avgLikesPerFollower") }},
		{Header: "Followers", Secondary: true, Fmt: func(r any) string { return intOrDash(r, "followers") }},
	}
	return render.WriteTable(w, cols, rows, flagCompact)
}

// writeCompetitiveShareOfVoice renders the `companies` array with share-of-voice
// metrics. Posts/Engagement are raw counts; PostVolumeShare% / EngagementShare%
// are percentages already encoded as numbers in the response.
func writeCompetitiveShareOfVoice(w io.Writer, body map[string]any) error {
	if resolveMode() == render.ModeJSON {
		return render.WriteJSON(w, body, flagCompact)
	}
	rows := extractCompanyRows(body)
	cols := []render.Column{
		{Header: "Name", Fmt: func(r any) string { return strOrDash(r, "name") }},
		{Header: "Posts", Fmt: func(r any) string { return intOrDash(r, "posts") }},
		{Header: "Engagement", Fmt: func(r any) string { return intOrDash(r, "engagement") }},
		{Header: "PostVolumeShare%", Fmt: func(r any) string { return floatOrDash(r, "postVolumeShare") }},
		{Header: "EngagementShare%", Fmt: func(r any) string { return floatOrDash(r, "engagementShare") }},
	}
	return render.WriteTable(w, cols, rows, flagCompact)
}

// extractCompanyRows pulls the top-level `companies` array out of a competitive
// response body, defending against nil bodies and unexpected shapes by
// returning an empty slice (table renders an empty body cleanly).
func extractCompanyRows(body map[string]any) []any {
	if body == nil {
		return nil
	}
	raw, ok := body["companies"]
	if !ok || raw == nil {
		return nil
	}
	arr, ok := raw.([]any)
	if !ok {
		return nil
	}
	return arr
}

// boolMarker renders a boolean-ish field as a short visual marker ("*"/"") so
// the IsPrimary column reads as a flag rather than a literal "true"/"false".
func boolMarker(row any, key string) string {
	m, ok := row.(map[string]any)
	if !ok {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	if b, ok := v.(bool); ok && b {
		return "*"
	}
	return ""
}
