// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"pokemon-tracker/internal/store"

	"github.com/spf13/cobra"
)

func newEbaySyncCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ebay-sync",
		Short: "Pull eBay active listings for tracked products (Browse API)",
		Long: `Queries the eBay Browse API for active fixed-price listings matching each
tracked product, converts prices to NZD, and stores them in box_listings with
source=ebay. Uses OAuth 2.0 Client Credentials — requires EBAY_CLIENT_ID and
EBAY_CLIENT_SECRET in the environment (App ID and Cert ID from developer.ebay.com).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			clientID := os.Getenv("EBAY_CLIENT_ID")
			clientSecret := os.Getenv("EBAY_CLIENT_SECRET")
			if clientID == "" || clientSecret == "" {
				return fmt.Errorf(
					"EBAY_CLIENT_ID and EBAY_CLIENT_SECRET not set.\n" +
						"Get your App ID (Client ID) and Cert ID (Client Secret) at developer.ebay.com,\n" +
						"then add to ~/.config/pokemon-tracker/env:\n" +
						"  EBAY_CLIENT_ID=\"...\"\n" +
						"  EBAY_CLIENT_SECRET=\"...\"",
				)
			}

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
			nameSet := map[string]bool{}
			var names []string
			for _, l := range listings {
				if !nameSet[l.ProductName] {
					nameSet[l.ProductName] = true
					names = append(names, l.ProductName)
				}
			}
			if len(names) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No products tracked — run sync first")
				return nil
			}
			logf(flags, "fetching eBay active listings for %d products", len(names))

			existingIDs, err := db.EbayProductIDs(ctx)
			if err != nil {
				return fmt.Errorf("loading existing eBay IDs: %w", err)
			}
			logf(flags, "%d existing eBay records in DB", len(existingIDs))

			client := &http.Client{Timeout: 30 * time.Second}

			var totalNew, totalSkip int
			for _, name := range names {
				items, err := ebayBrowseListings(ctx, client, clientID, clientSecret, name, names)
				if err != nil {
					logf(flags, "  %s: %v", truncate(name, 40), err)
					continue
				}

				var newCount int
				for _, item := range items {
					if existingIDs[item.ProductID] {
						totalSkip++
						continue
					}
					existingIDs[item.ProductID] = true

					if flags.dryRun {
						logf(flags, "  [dry-run] %-42s $%.2f NZD", truncate(item.ProductName, 42), item.PriceNZD)
						newCount++
						continue
					}
					if err := db.InsertListing(ctx, item); err != nil {
						logf(flags, "  insert error: %v", err)
						continue
					}
					newCount++
				}

				if newCount > 0 || len(items) > 0 {
					logf(flags, "  %-42s %d new listings", truncate(name, 42), newCount)
				}
				totalNew += newCount
				time.Sleep(500 * time.Millisecond) // Browse API allows higher rate than Finding API
			}

			suffix := dryRunSuffix(flags)
			fmt.Fprintf(cmd.OutOrStdout(), "ebay-sync%s complete: %d new listings stored, %d duplicates skipped\n", suffix, totalNew, totalSkip)
			return nil
		},
	}

	return cmd
}
