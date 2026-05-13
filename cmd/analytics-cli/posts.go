package main

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/neelmajmudar/analytics-cli/internal/apiclient"
	"github.com/neelmajmudar/analytics-cli/internal/client"
	"github.com/neelmajmudar/analytics-cli/internal/render"
)

// Flag values for `posts list`. The multi-value `*Ids` flags hold a single
// comma-separated string per the API contract — we forward the raw input
// verbatim so the backend's parseIdList handles trimming and validation.
var (
	postsListCompanyID       string
	postsListCompanyIDs      string
	postsListPersonID        string
	postsListPersonIDs       string
	postsListCategory        string
	postsListMediaType       string
	postsListDateFrom        string
	postsListDateTo          string
	postsListDayOfWeek       int
	postsListTimezone        string
	postsListIsClassified    bool
	postsListSource          string
	postsListIncludeReposts  bool
	postsListOnlyReposts     bool
	postsListIncludeReshares bool
	postsListLimit           int
	postsListOffset          int
	postsListSortBy          string
	postsListSortDir         string
)

func init() {
	f := postsListCmd.Flags()
	f.StringVar(&postsListCompanyID, "company-id", "", "single company UUID")
	f.StringVar(&postsListCompanyIDs, "company-ids", "", "comma-separated company UUIDs (wins over --company-id)")
	f.StringVar(&postsListPersonID, "person-id", "", "single person UUID")
	f.StringVar(&postsListPersonIDs, "person-ids", "", "comma-separated person UUIDs (wins over --person-id)")
	f.StringVar(&postsListCategory, "category", "", "post category (hiring|personal_story|company_update|customer_highlight|product_update|industry_insight|celebratory|event|meme)")
	f.StringVar(&postsListMediaType, "media-type", "", "media type (text_only|image|video|carousel|document|poll|other)")
	f.StringVar(&postsListDateFrom, "date-from", "", "inclusive lower bound on post_date (YYYY-MM-DD)")
	f.StringVar(&postsListDateTo, "date-to", "", "inclusive upper bound on post_date (YYYY-MM-DD)")
	f.IntVar(&postsListDayOfWeek, "day-of-week", 0, "filter by day-of-week (0=Sunday … 6=Saturday)")
	f.StringVar(&postsListTimezone, "timezone", "", "IANA timezone (only used with --day-of-week; backend default UTC)")
	f.BoolVar(&postsListIsClassified, "is-classified", false, "filter by is_classified; only sent when explicitly set")
	f.StringVar(&postsListSource, "source", "", "post source (company|people); ignored when --person-ids set")
	f.BoolVar(&postsListIncludeReposts, "include-reposts", true, "include repost rows (set --include-reposts=false to exclude)")
	f.BoolVar(&postsListOnlyReposts, "only-reposts", false, "restrict to repost rows only (wins over --include-reposts=false)")
	f.BoolVar(&postsListIncludeReshares, "include-reshares", false, "augment with reshare-pointer rows; only sent when explicitly set")
	f.IntVar(&postsListLimit, "limit", 100, "page size (1–1000)")
	f.IntVar(&postsListOffset, "offset", 0, "pagination offset")
	f.StringVar(&postsListSortBy, "sort-by", "", "sort column (post_date|like_count|comment_count|share_count)")
	f.StringVar(&postsListSortDir, "sort-dir", "", "sort direction (asc|desc)")

	postsCmd.AddCommand(postsListCmd, postsShowCmd)
}

var postsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List LinkedIn posts with filtering, sorting, and pagination",
	RunE: func(cmd *cobra.Command, args []string) error {
		params, err := buildListPostsParams(cmd)
		if err != nil {
			return err
		}

		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.ListPostsWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}

		envelope := resp.JSON200
		// JSON mode emits the whole envelope (data + total/limit/offset) so
		// scripts can paginate without scraping table footers.
		if resolveMode() == render.ModeJSON {
			return render.WriteJSON(cmd.OutOrStdout(), envelope, flagCompact)
		}

		var rows []map[string]any
		if envelope != nil && envelope.Data != nil {
			rows = make([]map[string]any, 0, len(*envelope.Data))
			for _, p := range *envelope.Data {
				rows = append(rows, map[string]any(p))
			}
		}
		return writePostsTable(cmd.OutOrStdout(), rows, envelope)
	},
}

var postsShowCmd = &cobra.Command{
	Use:   "show <post-id>",
	Short: "Show details for a single post",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseUUID(args[0], "post id")
		if err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetPostByIdWithResponse(rootCtx(), id)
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
		// Single-record details are always JSON — nested fields don't tabulate
		// cleanly. Honors --compact for minified JSON.
		return render.WriteJSON(cmd.OutOrStdout(), body, flagCompact)
	},
}

// buildListPostsParams maps CLI flags onto the generated client's params
// struct. Defaults (includeReposts=true, onlyReposts=false, limit=100,
// offset=0) only forward to the backend when the user explicitly set them —
// otherwise we omit so the server's own defaults remain authoritative and the
// wire payload stays minimal.
func buildListPostsParams(cmd *cobra.Command) (*client.ListPostsParams, error) {
	p := &client.ListPostsParams{}
	flags := cmd.Flags()

	if postsListCompanyID != "" {
		id, err := parseUUID(postsListCompanyID, "company id")
		if err != nil {
			return nil, err
		}
		p.CompanyId = ptr(client.CompanyId(id))
	}
	if postsListCompanyIDs != "" {
		p.CompanyIds = ptr(client.CompanyIds(postsListCompanyIDs))
	}
	if postsListPersonID != "" {
		id, err := parseUUID(postsListPersonID, "person id")
		if err != nil {
			return nil, err
		}
		p.PersonId = ptr(client.PersonId(id))
	}
	if postsListPersonIDs != "" {
		p.PersonIds = ptr(client.PersonIds(postsListPersonIDs))
	}
	if postsListCategory != "" {
		v, err := validateEnum(postsListCategory,
			func(s string) client.ListPostsParamsCategory {
				return client.ListPostsParamsCategory(s)
			}, "category")
		if err != nil {
			return nil, err
		}
		p.Category = ptr(v)
	}
	if postsListMediaType != "" {
		v, err := validateEnum(postsListMediaType,
			func(s string) client.ListPostsParamsMediaType {
				return client.ListPostsParamsMediaType(s)
			}, "media-type")
		if err != nil {
			return nil, err
		}
		p.MediaType = ptr(v)
	}
	if postsListDateFrom != "" {
		d, err := parseDate(postsListDateFrom, "date-from")
		if err != nil {
			return nil, err
		}
		p.DateFrom = ptr(client.DateFrom(d))
	}
	if postsListDateTo != "" {
		d, err := parseDate(postsListDateTo, "date-to")
		if err != nil {
			return nil, err
		}
		p.DateTo = ptr(client.DateTo(d))
	}
	if flags.Changed("day-of-week") {
		p.DayOfWeek = ptr(client.DayOfWeek(postsListDayOfWeek))
	}
	if postsListTimezone != "" {
		p.Timezone = ptr(client.Timezone(postsListTimezone))
	}
	if flags.Changed("is-classified") {
		p.IsClassified = ptr(client.IsClassified(postsListIsClassified))
	}
	if postsListSource != "" {
		v, err := validateEnum(postsListSource,
			func(s string) client.ListPostsParamsSource {
				return client.ListPostsParamsSource(s)
			}, "source")
		if err != nil {
			return nil, err
		}
		p.Source = ptr(v)
	}
	// includeReposts defaults to true server-side, so only forward when the
	// user explicitly set it to false.
	if flags.Changed("include-reposts") && !postsListIncludeReposts {
		p.IncludeReposts = ptr(client.IncludeReposts(false))
	}
	// onlyReposts defaults to false server-side; only forward when set true.
	if postsListOnlyReposts {
		p.OnlyReposts = ptr(client.OnlyReposts(true))
	}
	if flags.Changed("include-reshares") {
		p.IncludeReshares = ptr(client.IncludeReshares(postsListIncludeReshares))
	}
	if flags.Changed("limit") {
		p.Limit = ptr(client.Limit(postsListLimit))
	}
	if flags.Changed("offset") {
		p.Offset = ptr(client.Offset(postsListOffset))
	}
	if postsListSortBy != "" {
		v, err := validateEnum(postsListSortBy,
			func(s string) client.ListPostsParamsSortBy {
				return client.ListPostsParamsSortBy(s)
			}, "sort-by")
		if err != nil {
			return nil, err
		}
		p.SortBy = ptr(v)
	}
	if postsListSortDir != "" {
		v, err := validateEnum(postsListSortDir,
			func(s string) client.ListPostsParamsSortDir {
				return client.ListPostsParamsSortDir(s)
			}, "sort-dir")
		if err != nil {
			return nil, err
		}
		p.SortDir = ptr(v)
	}
	return p, nil
}

// postAuthorName picks the right author label for the table view. Reposts use
// the upstream `repost_author_name`; native posts use the nested
// `people.full_name` from the join.
func postAuthorName(row any) string {
	m, ok := row.(map[string]any)
	if !ok {
		return "—"
	}
	if isRepost, _ := m["is_repost"].(bool); isRepost {
		if v, ok := m["repost_author_name"].(string); ok && v != "" {
			return v
		}
	}
	if people, ok := m["people"].(map[string]any); ok {
		if name, ok := people["full_name"].(string); ok && name != "" {
			return name
		}
	}
	return "—"
}

// boolOrDash extracts a bool field and renders Yes/No, with — for missing.
func boolOrDash(row any, key string) string {
	m, ok := row.(map[string]any)
	if !ok {
		return "—"
	}
	v, ok := m[key]
	if !ok || v == nil {
		return "—"
	}
	if b, ok := v.(bool); ok {
		if b {
			return "Yes"
		}
		return "No"
	}
	return fmt.Sprintf("%v", v)
}

// writePostsTable renders the list as a table and appends a single footer
// line summarizing total/limit/offset taken from the response envelope.
func writePostsTable(w io.Writer, rows []map[string]any, env *client.PostListResponse) error {
	anyRows := make([]any, len(rows))
	for i, r := range rows {
		anyRows[i] = r
	}
	cols := []render.Column{
		{Header: "Date", Fmt: func(r any) string { return strOrDash(r, "post_date") }},
		{Header: "Person/Author", Fmt: postAuthorName},
		{Header: "Category", Fmt: func(r any) string { return strOrDash(r, "category") }},
		{Header: "Media", Fmt: func(r any) string { return strOrDash(r, "media_type") }},
		{Header: "Likes", Fmt: func(r any) string { return intOrDash(r, "like_count") }},
		{Header: "Comments", Fmt: func(r any) string { return intOrDash(r, "comment_count") }},
		{Header: "Shares", Secondary: true, Fmt: func(r any) string { return intOrDash(r, "share_count") }},
		{Header: "Classified", Secondary: true, Fmt: func(r any) string { return boolOrDash(r, "is_classified") }},
		{Header: "URL", Secondary: true, Fmt: func(r any) string { return strOrDash(r, "post_url") }},
	}

	footnote := formatPostsFooter(env, len(rows))
	return render.WriteTableWithFootnote(w, cols, anyRows, flagCompact, footnote)
}

// formatPostsFooter renders the "total=N  limit=L  offset=O" summary the
// posts list emits after its table. Falls back to the row count when the
// server omits `total`.
func formatPostsFooter(env *client.PostListResponse, rowCount int) string {
	total := rowCount
	limit := postsListLimit
	offset := postsListOffset
	if env != nil {
		if env.Total != nil {
			total = *env.Total
		}
		if env.Limit != nil {
			limit = *env.Limit
		}
		if env.Offset != nil {
			offset = *env.Offset
		}
	}
	return fmt.Sprintf("total=%d  limit=%d  offset=%d", total, limit, offset)
}
