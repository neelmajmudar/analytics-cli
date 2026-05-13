package main

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/neelmajmudar/analytics-cli/internal/apiclient"
	"github.com/neelmajmudar/analytics-cli/internal/render"
)

func init() {
	companiesCmd.AddCommand(companiesListCmd, companiesShowCmd)
}

var companiesListCmd = &cobra.Command{
	Use:   "list",
	Short: "List tracked companies with post and repost counts",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.ListCompaniesWithResponse(rootCtx())
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}
		var body []map[string]any
		if resp.JSON200 != nil {
			body = make([]map[string]any, 0, len(*resp.JSON200))
			for _, c := range *resp.JSON200 {
				body = append(body, map[string]any(c))
			}
		}
		return writeCompanies(cmd.OutOrStdout(), body)
	},
}

var companiesShowCmd = &cobra.Command{
	Use:   "show <company-id>",
	Short: "Show details for a single company",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseUUID(args[0], "company id")
		if err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetCompanyByIdWithResponse(rootCtx(), id)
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
		// Single-record details are always JSON — nested people array doesn't
		// tabulate cleanly. Honors --compact for minified JSON.
		return render.WriteJSON(cmd.OutOrStdout(), body, flagCompact)
	},
}

// writeCompanies emits a list of company maps as either a table or JSON
// depending on the global render mode.
func writeCompanies(w io.Writer, rows []map[string]any) error {
	if resolveMode() == render.ModeJSON {
		return render.WriteJSON(w, rows, flagCompact)
	}
	anyRows := make([]any, len(rows))
	for i, r := range rows {
		anyRows[i] = r
	}
	cols := []render.Column{
		{Header: "ID", Fmt: func(r any) string { return strOrDash(r, "id") }},
		{Header: "Name", Fmt: func(r any) string { return strOrDash(r, "name") }},
		{Header: "Industry", Secondary: true, Fmt: func(r any) string { return strOrDash(r, "industry") }},
		{Header: "Posts", Fmt: func(r any) string { return intOrDash(r, "post_count") }},
		{Header: "Reposts", Fmt: func(r any) string { return intOrDash(r, "repost_count") }},
		{Header: "Last scraped", Secondary: true, Fmt: func(r any) string { return strOrDash(r, "last_scraped_at") }},
	}
	return render.WriteTable(w, cols, anyRows, flagCompact)
}
