package main

import "github.com/spf13/cobra"

// Parent command groups. Each domain file (companies.go, analytics_*.go, etc.)
// AddCommand's its leaves into one of these. Defining them here once avoids
// duplicate registration across files and gives agents a stable handle.

var (
	companiesCmd = &cobra.Command{
		Use:   "companies",
		Short: "Inspect tracked LinkedIn companies",
	}
	peopleCmd = &cobra.Command{
		Use:   "people",
		Short: "Inspect people associated with tracked companies",
	}
	postsCmd = &cobra.Command{
		Use:   "posts",
		Short: "Inspect LinkedIn posts",
	}
	analyticsCmd = &cobra.Command{
		Use:   "analytics",
		Short: "Performance analytics across companies, people, and content",
	}
	compareCmd = &cobra.Command{
		Use:   "compare",
		Short: "Side-by-side comparisons across companies",
	}

	// Analytics sub-groups.
	analyticsCadenceCmd = &cobra.Command{
		Use:   "cadence",
		Short: "Posting cadence analytics (hourly, day-of-week, monthly)",
	}
	analyticsCategoriesCmd = &cobra.Command{
		Use:   "categories",
		Short: "Post-category analytics (breakdown, over-time, performance)",
	}
	analyticsMediaCmd = &cobra.Command{
		Use:   "media",
		Short: "Media-type analytics (image, video, document, carousel)",
	}
	analyticsTeamCmd = &cobra.Command{
		Use:   "team",
		Short: "Team-level activity analytics",
	}
	analyticsPersonCmd = &cobra.Command{
		Use:   "person",
		Short: "Per-person benchmarking and trends",
	}
	analyticsCompetitiveCmd = &cobra.Command{
		Use:   "competitive",
		Short: "Competitive benchmarking analytics",
	}
)

func init() {
	rootCmd.AddCommand(companiesCmd, peopleCmd, postsCmd, analyticsCmd, compareCmd)
	analyticsCmd.AddCommand(
		analyticsCadenceCmd,
		analyticsCategoriesCmd,
		analyticsMediaCmd,
		analyticsTeamCmd,
		analyticsPersonCmd,
		analyticsCompetitiveCmd,
	)
}
