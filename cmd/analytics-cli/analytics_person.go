package main

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/neelmajmudar/analytics-cli/internal/apiclient"
	"github.com/neelmajmudar/analytics-cli/internal/client"
	"github.com/neelmajmudar/analytics-cli/internal/cliexit"
	"github.com/neelmajmudar/analytics-cli/internal/render"
)

// personCommonFlags captures the four flags shared by every `analytics person`
// leaf. The "did the user set this?" probe is done at the call site via
// cmd.Flags().Changed(...) so we don't have to keep a mirror field in sync.
type personCommonFlags struct {
	primary        string
	peers          string
	includeReposts bool
	onlyReposts    bool
}

// Per-leaf flag-value vars. Bound once in init(); cobra populates them before
// any RunE fires. Each leaf has its own var so flag state stays isolated when
// commands are exercised in tests/scripts that re-parse args.
var (
	personAnalysisFlags           personCommonFlags
	personBenchmarkFlags          personCommonFlags
	personCadenceFlags            personCommonFlags
	personContentMixFlags         personCommonFlags
	personMediaEffectivenessFlags personCommonFlags
	personTopPostsFlags           personCommonFlags
	personTopPostsLimit           int
	personTrendsFlags             personCommonFlags
)

func init() {
	bindPersonFlags(personAnalysisCmd, &personAnalysisFlags)
	bindPersonFlags(personBenchmarkCmd, &personBenchmarkFlags)
	bindPersonFlags(personCadenceCmd, &personCadenceFlags)
	bindPersonFlags(personContentMixCmd, &personContentMixFlags)
	bindPersonFlags(personMediaEffectivenessCmd, &personMediaEffectivenessFlags)
	bindPersonFlags(personTopPostsCmd, &personTopPostsFlags)
	personTopPostsCmd.Flags().IntVar(&personTopPostsLimit, "limit", 20,
		"max posts to return (server clamps to [1,100])")
	bindPersonFlags(personTrendsCmd, &personTrendsFlags)

	analyticsPersonCmd.AddCommand(
		personAnalysisCmd,
		personBenchmarkCmd,
		personCadenceCmd,
		personContentMixCmd,
		personMediaEffectivenessCmd,
		personTopPostsCmd,
		personTrendsCmd,
	)
}

// bindPersonFlags wires the four shared `analytics person` flags onto cmd and
// marks the two required ones. The bool flags default to the API's documented
// defaults (true / false) so users see sane help text; whether a value is
// actually sent over the wire is decided later via cmd.Flags().Changed().
func bindPersonFlags(cmd *cobra.Command, f *personCommonFlags) {
	cmd.Flags().StringVar(&f.primary, "primary-person-id", "",
		"UUID of the primary person (required)")
	cmd.Flags().StringVar(&f.peers, "peer-person-ids", "",
		"comma-separated peer person UUIDs (required; at least one)")
	cmd.Flags().BoolVar(&f.includeReposts, "include-reposts", true,
		"include repost rows (default true; only sent when explicitly set)")
	cmd.Flags().BoolVar(&f.onlyReposts, "only-reposts", false,
		"restrict to repost rows only (wins over --include-reposts=false)")

	// MarkFlagRequired returns an error only when the flag is missing — which
	// it cannot be, since we just registered it. Ignoring the error keeps init
	// noise-free and is the same pattern Cobra examples use.
	_ = cmd.MarkFlagRequired("primary-person-id")
	_ = cmd.MarkFlagRequired("peer-person-ids")
}

// finalizeFlags validates peer-list input client-side so every leaf gets
// identical 400-prevention. Cobra's Changed(name) is read directly inside
// applyCommonToParams now — no need to mirror it into the struct.
func finalizeFlags(_ *cobra.Command, f *personCommonFlags) error {
	return validatePeerPersonIds(f.peers)
}

// validatePeerPersonIds enforces the matrix's "≥1 UUID" rule client-side so we
// surface a BadInput exit code (2) instead of round-tripping a 400. Empty
// segments around commas are tolerated to match the server's parseIdList.
func validatePeerPersonIds(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return cliexit.Newf(cliexit.BadInput, "--peer-person-ids requires at least one UUID")
	}
	seen := 0
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if _, err := parseUUID(part, "peer person id"); err != nil {
			return err
		}
		seen++
	}
	if seen == 0 {
		return cliexit.Newf(cliexit.BadInput, "--peer-person-ids requires at least one UUID")
	}
	return nil
}

// applyCommonToParams fills in the four shared fields on any params struct via
// small setter closures supplied by the caller. Using closures keeps this
// helper free of generics over the seven distinct params types while still
// avoiding seven copies of the same conditional logic.
func applyCommonToParams(
	cmd *cobra.Command,
	f *personCommonFlags,
	setPrimary func(client.PrimaryPersonId),
	setPeers func(client.PeerPersonIds),
	setIncludeReposts func(client.IncludeReposts),
	setOnlyReposts func(client.OnlyReposts),
) error {
	primary, err := parseUUID(f.primary, "primary person id")
	if err != nil {
		return err
	}
	setPrimary(client.PrimaryPersonId(primary))
	// PeerPersonIds is a string typedef. We forward the raw comma-separated
	// value — the server parses it. validatePeerPersonIds already ensured each
	// segment is UUID-shaped.
	setPeers(client.PeerPersonIds(strings.TrimSpace(f.peers)))
	if cmd.Flags().Changed("include-reposts") && !f.includeReposts {
		// Default is true; only send when toggled off, per matrix §3.
		setIncludeReposts(client.IncludeReposts(false))
	}
	if cmd.Flags().Changed("only-reposts") && f.onlyReposts {
		// Default is false; only send when toggled on, per matrix §3.
		setOnlyReposts(client.OnlyReposts(true))
	}
	return nil
}

// writeOpaque is the fallback renderer for the six person endpoints whose
// shapes are too varied/nested to tabulate. In table mode we print a short
// hint and then emit JSON so the user gets *something* useful without us
// inventing per-endpoint column schemes that would rot as the API evolves.
func writeOpaque(w io.Writer, cmdName string, body any) error {
	if resolveMode() == render.ModeJSON {
		return render.WriteJSON(w, body, flagCompact)
	}
	if _, err := fmt.Fprintf(w, "%s — use --json for the full response\n", cmdName); err != nil {
		return err
	}
	return render.WriteJSON(w, body, flagCompact)
}

// ---- analysis ----------------------------------------------------------

var personAnalysisCmd = &cobra.Command{
	Use:   "analysis",
	Short: "Run a primary-vs-peers person analysis",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := finalizeFlags(cmd, &personAnalysisFlags); err != nil {
			return err
		}
		params := &client.GetPersonAnalysisParams{}
		if err := applyCommonToParams(cmd, &personAnalysisFlags,
			func(v client.PrimaryPersonId) { params.PrimaryPersonId = v },
			func(v client.PeerPersonIds) { params.PeerPersonIds = v },
			func(v client.IncludeReposts) { params.IncludeReposts = ptr(v) },
			func(v client.OnlyReposts) { params.OnlyReposts = ptr(v) },
		); err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetPersonAnalysisWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}
		var body any
		if resp.JSON200 != nil {
			body = *resp.JSON200
		}
		return writeOpaque(cmd.OutOrStdout(), "analysis", body)
	},
}

// ---- benchmark ---------------------------------------------------------

var personBenchmarkCmd = &cobra.Command{
	Use:   "benchmark",
	Short: "Benchmark a primary person against peers",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := finalizeFlags(cmd, &personBenchmarkFlags); err != nil {
			return err
		}
		params := &client.GetPersonBenchmarkParams{}
		if err := applyCommonToParams(cmd, &personBenchmarkFlags,
			func(v client.PrimaryPersonId) { params.PrimaryPersonId = v },
			func(v client.PeerPersonIds) { params.PeerPersonIds = v },
			func(v client.IncludeReposts) { params.IncludeReposts = ptr(v) },
			func(v client.OnlyReposts) { params.OnlyReposts = ptr(v) },
		); err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetPersonBenchmarkWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}
		var body any
		if resp.JSON200 != nil {
			body = *resp.JSON200
		}
		return writeOpaque(cmd.OutOrStdout(), "benchmark", body)
	},
}

// ---- cadence -----------------------------------------------------------

var personCadenceCmd = &cobra.Command{
	Use:   "cadence",
	Short: "Show posting cadence for a person vs peers",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := finalizeFlags(cmd, &personCadenceFlags); err != nil {
			return err
		}
		params := &client.GetPersonCadenceParams{}
		if err := applyCommonToParams(cmd, &personCadenceFlags,
			func(v client.PrimaryPersonId) { params.PrimaryPersonId = v },
			func(v client.PeerPersonIds) { params.PeerPersonIds = v },
			func(v client.IncludeReposts) { params.IncludeReposts = ptr(v) },
			func(v client.OnlyReposts) { params.OnlyReposts = ptr(v) },
		); err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetPersonCadenceWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}
		var body any
		if resp.JSON200 != nil {
			body = *resp.JSON200
		}
		return writeOpaque(cmd.OutOrStdout(), "cadence", body)
	},
}

// ---- content-mix -------------------------------------------------------

var personContentMixCmd = &cobra.Command{
	Use:   "content-mix",
	Short: "Show category mix for a person vs peers",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := finalizeFlags(cmd, &personContentMixFlags); err != nil {
			return err
		}
		params := &client.GetPersonContentMixParams{}
		if err := applyCommonToParams(cmd, &personContentMixFlags,
			func(v client.PrimaryPersonId) { params.PrimaryPersonId = v },
			func(v client.PeerPersonIds) { params.PeerPersonIds = v },
			func(v client.IncludeReposts) { params.IncludeReposts = ptr(v) },
			func(v client.OnlyReposts) { params.OnlyReposts = ptr(v) },
		); err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetPersonContentMixWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}
		var body any
		if resp.JSON200 != nil {
			body = *resp.JSON200
		}
		return writeOpaque(cmd.OutOrStdout(), "content-mix", body)
	},
}

// ---- media-effectiveness -----------------------------------------------

var personMediaEffectivenessCmd = &cobra.Command{
	Use:   "media-effectiveness",
	Short: "Show media-type effectiveness for a person vs peers",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := finalizeFlags(cmd, &personMediaEffectivenessFlags); err != nil {
			return err
		}
		params := &client.GetPersonMediaEffectivenessParams{}
		if err := applyCommonToParams(cmd, &personMediaEffectivenessFlags,
			func(v client.PrimaryPersonId) { params.PrimaryPersonId = v },
			func(v client.PeerPersonIds) { params.PeerPersonIds = v },
			func(v client.IncludeReposts) { params.IncludeReposts = ptr(v) },
			func(v client.OnlyReposts) { params.OnlyReposts = ptr(v) },
		); err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetPersonMediaEffectivenessWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}
		var body any
		if resp.JSON200 != nil {
			body = *resp.JSON200
		}
		return writeOpaque(cmd.OutOrStdout(), "media-effectiveness", body)
	},
}

// ---- top-posts ---------------------------------------------------------

var personTopPostsCmd = &cobra.Command{
	Use:   "top-posts",
	Short: "List top-performing posts for a person vs peers",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := finalizeFlags(cmd, &personTopPostsFlags); err != nil {
			return err
		}
		params := &client.GetPersonTopPostsParams{}
		if err := applyCommonToParams(cmd, &personTopPostsFlags,
			func(v client.PrimaryPersonId) { params.PrimaryPersonId = v },
			func(v client.PeerPersonIds) { params.PeerPersonIds = v },
			func(v client.IncludeReposts) { params.IncludeReposts = ptr(v) },
			func(v client.OnlyReposts) { params.OnlyReposts = ptr(v) },
		); err != nil {
			return err
		}
		// Only forward --limit when the user actually set it; otherwise let the
		// server apply its documented default of 20. The server clamps to [1,100]
		// so we don't validate the bounds client-side.
		if cmd.Flags().Changed("limit") {
			params.Limit = ptr(client.LimitPersonTopPosts(personTopPostsLimit))
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetPersonTopPostsWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}
		var body map[string]any
		if resp.JSON200 != nil {
			body = *resp.JSON200
		}
		return writeTopPosts(cmd.OutOrStdout(), body)
	},
}

// writeTopPosts is the one person-leaf renderer that tabulates. The response
// envelope is `{ posts: [...] }`-ish (varies); we look for an array under
// common keys and fall back to the opaque renderer if we can't find one.
func writeTopPosts(w io.Writer, body map[string]any) error {
	if resolveMode() == render.ModeJSON {
		return render.WriteJSON(w, body, flagCompact)
	}
	posts := extractPostsArray(body)
	if posts == nil {
		// Defensive: shape didn't match — degrade to opaque rather than
		// silently print an empty table.
		return writeOpaque(w, "top-posts", body)
	}

	// Sort by likes desc. We sort a shallow copy so the JSON body is untouched
	// in case future code paths want to re-emit it.
	sorted := make([]any, len(posts))
	copy(sorted, posts)
	sort.SliceStable(sorted, func(i, j int) bool {
		mi, _ := sorted[i].(map[string]any)
		mj, _ := sorted[j].(map[string]any)
		return floatField(mi, "like_count") > floatField(mj, "like_count")
	})

	cols := []render.Column{
		{Header: "Date", Fmt: func(r any) string { return strOrDash(r, "post_date") }},
		{Header: "Author", Fmt: func(r any) string { return strOrDash(r, "full_name") }},
		{Header: "Category", Fmt: func(r any) string { return strOrDash(r, "category") }},
		{Header: "Likes", Fmt: func(r any) string { return intOrDash(r, "like_count") }},
		{Header: "Comments", Fmt: func(r any) string { return intOrDash(r, "comment_count") }},
		{Header: "Engagement", Fmt: func(r any) string { return floatOrDash(r, "engagement_rate") }},
		{Header: "URL", Secondary: true, Fmt: func(r any) string { return strOrDash(r, "post_url") }},
	}
	return render.WriteTable(w, cols, sorted, flagCompact)
}

// extractPostsArray pulls the first array of post-like objects out of the
// response body. We probe several reasonable keys so the renderer keeps
// working as the server shape stabilizes; if nothing matches we return nil
// and the caller falls back to the opaque view.
func extractPostsArray(body map[string]any) []any {
	if body == nil {
		return nil
	}
	for _, key := range []string{"posts", "top_posts", "topPosts", "rows", "data", "items"} {
		if v, ok := body[key]; ok {
			if arr, ok := v.([]any); ok {
				return arr
			}
		}
	}
	return nil
}

// ---- trends ------------------------------------------------------------

var personTrendsCmd = &cobra.Command{
	Use:   "trends",
	Short: "Show engagement trends for a person vs peers",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := finalizeFlags(cmd, &personTrendsFlags); err != nil {
			return err
		}
		params := &client.GetPersonTrendsParams{}
		if err := applyCommonToParams(cmd, &personTrendsFlags,
			func(v client.PrimaryPersonId) { params.PrimaryPersonId = v },
			func(v client.PeerPersonIds) { params.PeerPersonIds = v },
			func(v client.IncludeReposts) { params.IncludeReposts = ptr(v) },
			func(v client.OnlyReposts) { params.OnlyReposts = ptr(v) },
		); err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetPersonTrendsWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}
		var body any
		if resp.JSON200 != nil {
			body = *resp.JSON200
		}
		return writeOpaque(cmd.OutOrStdout(), "trends", body)
	},
}
