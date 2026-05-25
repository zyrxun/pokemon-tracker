// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"fmt"

	"pokemon-tracker/internal/store"

	"github.com/spf13/cobra"
)

func newPriceChartingSyncCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pricecharting-sync",
		Short: "Fetch global sealed product prices from PriceCharting.com (USD→NZD)",
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			ctx := cmd.Context()

			listings, err := db.GetLatestListings(ctx)
			if err != nil {
				return fmt.Errorf("loading listings: %w", err)
			}

			// Deduplicate product names, preserve rank order
			seen := map[string]bool{}
			var products []string
			for _, l := range listings {
				if !seen[l.ProductName] {
					seen[l.ProductName] = true
					products = append(products, l.ProductName)
				}
			}

			if flags.dryRun {
				logf(flags, "[dry-run] would fetch PriceCharting data for %d products", len(products))
				for i, p := range products {
					if i >= 5 {
						logf(flags, "  ... and %d more", len(products)-5)
						break
					}
					logf(flags, "  %s", p)
				}
				return nil
			}

			logf(flags, "fetching PriceCharting prices for %d products...", len(products))
			rows, err := scrapePriceChartingGo(ctx, products)
			if err != nil {
				return fmt.Errorf("pricecharting scrape: %w", err)
			}

			var stored int
			for _, l := range rows {
				if err := db.InsertListing(ctx, l); err != nil {
					fmt.Printf("warning: insert failed for %s: %v\n", l.ProductName, err)
					continue
				}
				logf(flags, "  %s: $%.2f NZD (from $%.2f USD)", truncate(l.ProductName, 40), l.PriceNZD, l.PriceNZD/pcUSDToNZD)
				stored++
			}

			logf(flags, "pricecharting-sync complete: %d/%d products stored", stored, len(products))
			return nil
		},
	}
	return cmd
}
