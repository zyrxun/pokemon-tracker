// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

type rootFlags struct {
	dbPath  string
	dryRun  bool
	asJSON  bool
	quiet   bool
}

func Execute() error {
	var flags rootFlags
	root := &cobra.Command{
		Use:          "pokemon-tracker",
		Short:        "NZ Pokemon box tracker — aggregates TCGPlayer, Cardmarket, and TradeMe into a unified ranked view",
		SilenceUsage: true,
		Version:      "1.0.0",
	}
	root.SetVersionTemplate("pokemon-tracker {{ .Version }}\n")

	root.PersistentFlags().StringVar(&flags.dbPath, "db", "", "Database path (default: ~/.config/pokemon-tracker/tracker.db)")
	root.PersistentFlags().BoolVar(&flags.dryRun, "dry-run", false, "Preview actions without executing")
	root.PersistentFlags().BoolVar(&flags.asJSON, "json", false, "Output as JSON")
	root.PersistentFlags().BoolVar(&flags.quiet, "quiet", false, "Suppress non-essential output")

	root.AddCommand(newSyncCmd(&flags))
	root.AddCommand(newDropSyncCmd(&flags))
	root.AddCommand(newRetailSyncCmd(&flags))
	root.AddCommand(newRankCmd(&flags))
	root.AddCommand(newAlertCmd(&flags))
	root.AddCommand(newDashboardCmd(&flags))
	root.AddCommand(newWatchlistCmd(&flags))
	root.AddCommand(newSourceCmd(&flags))
	root.AddCommand(newAliasCmd(&flags))
	root.AddCommand(newCaptureHarCmd(&flags))
	root.AddCommand(newSentimentSyncCmd(&flags))
	root.AddCommand(newPriceChartingSyncCmd(&flags))
	root.AddCommand(newOutcomeCheckCmd(&flags))
	root.AddCommand(newTrainModelCmd(&flags))
	root.AddCommand(newChartCmd(&flags))
	root.AddCommand(newBackfillSentimentCmd(&flags))
	root.AddCommand(newPriceChartingHistoryCmd(&flags))
	root.AddCommand(newDiscoverSetsCmd(&flags))
	root.AddCommand(newEbaySyncCmd(&flags))
	root.AddCommand(newWebhookServerCmd(&flags))
	root.AddCommand(newServeCmd(&flags))

	return root.Execute()
}

func dbPath(flags *rootFlags) string {
	if flags.dbPath != "" {
		return flags.dbPath
	}
	if v := os.Getenv("POKEMON_TRACKER_DB"); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return home + "/.config/pokemon-tracker/tracker.db"
}

func logf(flags *rootFlags, format string, args ...any) {
	if !flags.quiet {
		fmt.Fprintf(os.Stderr, format+"\n", args...)
	}
}
