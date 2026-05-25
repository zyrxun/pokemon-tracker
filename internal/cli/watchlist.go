// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"pokemon-tracker/internal/store"

	"github.com/spf13/cobra"
)

func newWatchlistCmd(flags *rootFlags) *cobra.Command {
	parent := &cobra.Command{
		Use:   "watchlist",
		Short: "Manage the list of boxes to watch for price-drop alerts",
	}
	parent.AddCommand(newWatchlistAddCmd(flags))
	parent.AddCommand(newWatchlistListCmd(flags))
	parent.AddCommand(newWatchlistDeleteCmd(flags))
	return parent
}

func newWatchlistAddCmd(flags *rootFlags) *cobra.Command {
	var priceAlert float64

	cmd := &cobra.Command{
		Use:     "add <product-name>",
		Short:   "Add a box to the watchlist",
		Args:    cobra.ExactArgs(1),
		Example: `pokemon-tracker watchlist add "Pokemon Prismatic Evolutions Booster Box" --price-alert 180`,
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			name := args[0]
			productID := strings.ToLower(strings.ReplaceAll(name, " ", "-"))
			if flags.dryRun {
				fmt.Fprintf(cmd.OutOrStdout(), "[dry-run] would add %q to watchlist\n", name)
				return nil
			}
			var alertVal interface{}
			if priceAlert > 0 {
				alertVal = priceAlert
			}
			_, err = db.DB().ExecContext(cmd.Context(), `
				INSERT INTO watchlist (product_id, product_name, price_alert_nzd, added_at)
				VALUES (?, ?, ?, ?)
				ON CONFLICT(product_id) DO UPDATE SET price_alert_nzd=excluded.price_alert_nzd, enabled=1`,
				productID, name, alertVal, time.Now().UTC().Format(time.RFC3339))
			if err != nil {
				return fmt.Errorf("adding to watchlist: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Added %q to watchlist\n", name)
			return nil
		},
	}
	cmd.Flags().Float64Var(&priceAlert, "price-alert", 0, "Alert when price drops below this NZD value")
	return cmd
}

func newWatchlistListCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List watchlisted boxes",
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			rows, err := db.GetWatchlist(cmd.Context())
			if err != nil {
				return fmt.Errorf("loading watchlist: %w", err)
			}

			if flags.asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(rows)
			}

			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 2, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tPRICE ALERT NZD\tENABLED\tADDED")
			for _, r := range rows {
				alert := "-"
				if r.PriceAlertNZD > 0 {
					alert = "$" + strconv.FormatFloat(r.PriceAlertNZD, 'f', 2, 64)
				}
				enabled := "yes"
				if !r.Enabled {
					enabled = "no"
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.ProductName, alert, enabled, r.AddedAt)
			}
			return tw.Flush()
		},
	}
}

func newWatchlistDeleteCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "delete <product-name>",
		Short: "Remove a box from the watchlist",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			if flags.dryRun {
				fmt.Fprintf(cmd.OutOrStdout(), "[dry-run] would remove %q from watchlist\n", args[0])
				return nil
			}
			productID := strings.ToLower(strings.ReplaceAll(args[0], " ", "-"))
			_, err = db.DB().ExecContext(cmd.Context(), `DELETE FROM watchlist WHERE product_id=?`, productID)
			if err != nil {
				return fmt.Errorf("removing from watchlist: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Removed %q from watchlist\n", args[0])
			return nil
		},
	}
}
