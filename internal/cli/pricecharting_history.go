// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"fmt"
	"net/http"
	"time"

	"pokemon-tracker/internal/store"

	"github.com/spf13/cobra"
)

func newPriceChartingHistoryCmd(flags *rootFlags) *cobra.Command {
	var weeksBack int

	cmd := &cobra.Command{
		Use:   "pricecharting-history",
		Short: "Backfill historical PriceCharting prices into box_listings for the backtest chart",
		Long: `Fetches historical price data (VGPC.chart_data) from PriceCharting product pages
and inserts backdated box_listings rows with source=pricecharting. Skips rows that
already exist within ±4 days of an existing pricecharting listing for that product.

Prices are monthly snapshots (PriceCharting update cadence). The last --weeks weeks
are kept; older points are skipped.`,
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
			seen := map[string]bool{}
			var products []string
			for _, l := range listings {
				if !seen[l.ProductName] {
					seen[l.ProductName] = true
					products = append(products, l.ProductName)
				}
			}
			if len(products) == 0 {
				return fmt.Errorf("no products in database — run sync first")
			}

			cutoff := time.Now().UTC().AddDate(0, 0, -(weeksBack * 7))
			logf(flags, "fetching PriceCharting history for %d products (since %s)",
				len(products), cutoff.Format("2006-01-02"))

			client := &http.Client{Timeout: 30 * time.Second}
			var totalStored, totalSkipped int

			for _, productName := range products {
				// Find PriceCharting product ID via search API
				pcProd, err := pcSearch(ctx, client, productName)
				if err != nil || pcProd == nil {
					logf(flags, "  %s: not found on PriceCharting", truncate(productName, 40))
					time.Sleep(pcSleepBetween)
					continue
				}

				time.Sleep(pcSleepBetween)

				histPts, err := pcFetchPriceHistory(ctx, client, pcProd)
				if err != nil {
					logf(flags, "  %s: history fetch error: %v", truncate(productName, 40), err)
					time.Sleep(pcSleepBetween)
					continue
				}
				if len(histPts) == 0 {
					logf(flags, "  %s: no historical price data", truncate(productName, 40))
					time.Sleep(pcSleepBetween)
					continue
				}

				// Load existing pricecharting history for this product to check for duplicates
				existing, _ := db.PriceHistory(ctx, productName, weeksBack*7+10)

				var stored int
				for _, pt := range histPts {
					if pt.SnappedAt.Before(cutoff) {
						continue // too old
					}

					// Skip if a pricecharting row already exists within ±4 days
					if priceHistRowNearDate(existing, pt.SnappedAt, 4) {
						totalSkipped++
						continue
					}

					if flags.dryRun {
						logf(flags, "  [dry-run] %s: %s $%.2f USD", truncate(productName, 40),
							pt.SnappedAt.Format("2006-01-02"), pt.PriceUSD)
						stored++
						continue
					}

					err := db.InsertListing(ctx, store.BoxListing{
						ProductID:   fmt.Sprintf("pricecharting:%s", pcProd.ID),
						ProductName: productName,
						Source:      "pricecharting",
						PriceNZD:    pt.PriceUSD * pcUSDToNZD,
						SnappedAt:   pt.SnappedAt.Format(time.RFC3339),
					})
					if err != nil {
						logf(flags, "  %s: insert error: %v", truncate(productName, 40), err)
						continue
					}
					stored++
				}

				if stored > 0 {
					suffix := ""
					if flags.dryRun {
						suffix = " [dry-run]"
					}
					logf(flags, "  %s: %d historical points%s", truncate(productName, 40), stored, suffix)
				}
				totalStored += stored

				time.Sleep(pcSleepBetween)
			}

			logf(flags, "pricecharting-history complete: %d points stored, %d skipped%s",
				totalStored, totalSkipped, dryRunSuffix(flags))
			return nil
		},
	}

	cmd.Flags().IntVar(&weeksBack, "weeks", 13, "Number of weeks of history to import")
	return cmd
}

// priceHistRowNearDate returns true if any PricePoint in existing has source=pricecharting
// and a snapped_at within absWindowDays of targetDate.
func priceHistRowNearDate(existing []store.PricePoint, targetDate time.Time, absWindowDays int) bool {
	windowSecs := float64(absWindowDays * 86400)
	for _, p := range existing {
		if p.Source != "pricecharting" {
			continue
		}
		t, err := time.Parse(time.RFC3339, p.SnappedAt)
		if err != nil {
			t, err = time.Parse("2006-01-02 15:04:05", p.SnappedAt)
			if err != nil {
				continue
			}
		}
		diff := targetDate.Sub(t).Seconds()
		if diff < 0 {
			diff = -diff
		}
		if diff <= windowSecs {
			return true
		}
	}
	return false
}
