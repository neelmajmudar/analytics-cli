package main

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/neelmajmudar/analytics-cli/internal/apiclient"
	"github.com/neelmajmudar/analytics-cli/internal/client"
	"github.com/neelmajmudar/analytics-cli/internal/render"
)

// Flag values for `people list`. Bound once at init time so the var lives for
// the lifetime of the process — Cobra populates them before RunE.
var (
	peopleListCompanyID string
)

func init() {
	peopleListCmd.Flags().StringVar(&peopleListCompanyID, "company-id", "",
		"filter people to a single company UUID")

	peopleCmd.AddCommand(peopleListCmd, peopleShowCmd)
}

var peopleListCmd = &cobra.Command{
	Use:   "list",
	Short: "List people associated with tracked companies",
	RunE: func(cmd *cobra.Command, args []string) error {
		params := &client.ListPeopleParams{}
		if peopleListCompanyID != "" {
			id, err := parseUUID(peopleListCompanyID, "company id")
			if err != nil {
				return err
			}
			params.CompanyId = ptr(client.CompanyId(id))
		}

		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.ListPeopleWithResponse(rootCtx(), params)
		if err != nil {
			return apiclient.MapTransport(err)
		}
		if mErr := apiclient.MapStatus(resp.StatusCode(), resp.Body); mErr != nil {
			return mErr
		}
		var body []map[string]any
		if resp.JSON200 != nil {
			body = make([]map[string]any, 0, len(*resp.JSON200))
			for _, p := range *resp.JSON200 {
				body = append(body, map[string]any(p))
			}
		}
		return writePeople(cmd.OutOrStdout(), body)
	},
}

var peopleShowCmd = &cobra.Command{
	Use:   "show <person-id>",
	Short: "Show details for a single person",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseUUID(args[0], "person id")
		if err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		resp, err := c.GetPersonByIdWithResponse(rootCtx(), id)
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

// writePeople emits a list of person maps as either a table or JSON depending
// on the global render mode.
func writePeople(w io.Writer, rows []map[string]any) error {
	if resolveMode() == render.ModeJSON {
		return render.WriteJSON(w, rows, flagCompact)
	}
	anyRows := make([]any, len(rows))
	for i, r := range rows {
		anyRows[i] = r
	}
	cols := []render.Column{
		{Header: "ID", Fmt: func(r any) string { return strOrDash(r, "id") }},
		{Header: "Name", Fmt: func(r any) string { return strOrDash(r, "full_name") }},
		{Header: "Role", Secondary: true, Fmt: func(r any) string { return strOrDash(r, "role") }},
		{Header: "Followers", Fmt: func(r any) string { return intOrDash(r, "follower_count") }},
		{Header: "Posts", Fmt: func(r any) string { return intOrDash(r, "post_count") }},
		{Header: "Reposts", Fmt: func(r any) string { return intOrDash(r, "repost_count") }},
	}
	return render.WriteTable(w, cols, anyRows, flagCompact)
}
