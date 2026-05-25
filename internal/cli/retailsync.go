// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"pokemon-tracker/internal/store"

	"github.com/spf13/cobra"
)

// mightyape omitted — DataDome blocks all HTTP/Playwright requests; no public search API key found
var allSites = []string{"thewarehouse", "kmart", "farmers", "jbhifi", "toysworld", "cardmerchant", "pokemoncenter"}

type rawRetailListing struct {
	ProductName string  `json:"product_name"`
	Site        string  `json:"site"`
	URL         string  `json:"url"`
	PriceNZD    float64 `json:"price_nzd"`
	InStock     bool    `json:"in_stock"`
	Location    string  `json:"location"`
}

func scraperDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "printing-press", "library", "pokemon-tracker", "scrapers")
}

func newRetailSyncCmd(flags *rootFlags) *cobra.Command {
	var sites []string

	cmd := &cobra.Command{
		Use:   "retail-sync",
		Short: "Scrape NZ retail sites for Pokemon box stock and prices",
		Long: `Runs Playwright scrapers against NZ retail sites (The Warehouse, Kmart, Farmers,
JB Hi-Fi, Toys World, Mighty Ape) and stores stock/price data into the local
retail_stock table. Use 'dashboard' to view results; 'alert' fires back-in-stock
notifications for top-10 ranked boxes.`,
		Example: strings.TrimSpace(`
  pokemon-tracker retail-sync
  pokemon-tracker retail-sync --sites thewarehouse,kmart
  pokemon-tracker retail-sync --dry-run`),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(sites) == 0 {
				sites = allSites
			}

			scraper := filepath.Join(scraperDir(), "scrape.js")
			if _, err := os.Stat(scraper); err != nil {
				return fmt.Errorf("scraper not found at %s: %w", scraper, err)
			}

			if flags.dryRun {
				for _, site := range sites {
					fmt.Fprintf(cmd.OutOrStdout(), "[dry-run] would scrape: %s\n", site)
				}
				return nil
			}

			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			var totalStored int
			for _, site := range sites {
				logf(flags, "scraping %s...", site)

				var rows []store.RetailStockRow
				var scrapeErr error

				// Sites with pure Go implementations
				if site == "cardmerchant" {
					rows, scrapeErr = scrapeCardMerchantGo(cmd.Context())
				} else if site == "kmart" {
					rows, scrapeErr = scrapeKmartGo(cmd.Context())
				} else if site == "farmers" {
					rows, scrapeErr = scrapeFarmersGo(cmd.Context())
				} else if site == "jbhifi" {
					rows, scrapeErr = scrapeJBHiFiGo(cmd.Context())
				} else {
					// Playwright-based scraper for other sites
					nodeCmd := exec.CommandContext(cmd.Context(), "node", scraper, site)
					nodeCmd.Env = append(os.Environ(), "NODE_NO_WARNINGS=1")
					nodeCmd.Stderr = os.Stderr
					out, err := nodeCmd.Output()

					if err != nil {
						fmt.Fprintf(os.Stderr, "warning: %s scrape failed: %v\n", site, err)
						continue
					}
					var listings []rawRetailListing
					if err := json.Unmarshal(out, &listings); err != nil {
						fmt.Fprintf(os.Stderr, "warning: %s parse error: %v\n", site, err)
						continue
					}
					for _, l := range listings {
						if l.PriceNZD == 0 {
							continue
						}
						rows = append(rows, store.RetailStockRow{
							ProductName: l.ProductName,
							Site:        site,
							URL:         l.URL,
							PriceNZD:    l.PriceNZD,
							InStock:     l.InStock,
							Location:    l.Location,
						})
					}
				}

				if scrapeErr != nil {
					fmt.Fprintf(os.Stderr, "warning: %s scrape failed: %v\n", site, scrapeErr)
					continue
				}
				if len(rows) == 0 {
					logf(flags, "  %s: 0 products found (may be blocked or no stock)", site)
					continue
				}

				var stored int
				for _, row := range rows {
					if err := db.UpsertRetailStock(cmd.Context(), row); err != nil {
						fmt.Fprintf(os.Stderr, "warning: insert failed for %s/%s: %v\n", site, row.ProductName, err)
						continue
					}
					stored++
				}
				logf(flags, "  %s: %d products stored", site, stored)
				totalStored += stored
			}

			logf(flags, "retail-sync complete: %d total products stored", totalStored)
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&sites, "sites", nil, fmt.Sprintf("Comma-separated sites to scrape (default: all). Options: %s", strings.Join(allSites, ",")))
	return cmd
}
