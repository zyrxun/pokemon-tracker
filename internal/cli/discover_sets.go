// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"pokemon-tracker/internal/store"

	"github.com/spf13/cobra"
)

const (
	tcgIOBaseURL = "https://api.pokemontcg.io/v2"
)

type tcgSet struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Series      string `json:"series"`
	ReleaseDate string `json:"releaseDate"` // "2026-03-27"
}

type tcgSetsResponse struct {
	Data       []tcgSet `json:"data"`
	TotalCount int      `json:"totalCount"`
}

// standardProducts returns the canonical sealed product suffixes to check per set.
var standardProducts = []string{
	"Elite Trainer Box",
	"Booster Box",
	"Booster Bundle",
	"Booster Pack",
	"Pokemon Center Elite Trainer Box",
	"Ultra Premium Collection",
	"Special Collection",
	"Premium Collection",
}

func newDiscoverSetsCmd(flags *rootFlags) *cobra.Command {
	var months int
	var includeUpcoming bool

	cmd := &cobra.Command{
		Use:   "discover-sets",
		Short: "Find new Pokemon TCG sets and their products not yet in the tracker",
		Long: `Queries the Pokemon TCG API (pokemontcg.io) for recent sets, then checks JB Hi-Fi
for matching products via their Algolia search. Reports which products are already
tracked vs which ones we're missing — run retail-sync to pull in any new ones found.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			ctx := cmd.Context()

			// Load all currently tracked product names (both secondary market and retail)
			listings, err := db.GetLatestListings(ctx)
			if err != nil {
				return fmt.Errorf("loading listings: %w", err)
			}
			tracked := map[string]bool{}
			for _, l := range listings {
				tracked[strings.ToLower(l.ProductName)] = true
			}
			retailStock, err := db.GetAllLatestRetailStock(ctx)
			if err != nil {
				return fmt.Errorf("loading retail stock: %w", err)
			}
			for _, r := range retailStock {
				tracked[strings.ToLower(r.ProductName)] = true
			}

			// Fetch recent sets from pokemontcg.io
			sets, err := fetchRecentSets(ctx, months, includeUpcoming)
			if err != nil {
				return fmt.Errorf("fetching sets from pokemontcg.io: %w", err)
			}
			logf(flags, "found %d sets from the last %d months", len(sets), months)

			// Check JB Hi-Fi for each set × standard product type
			client := &http.Client{Timeout: 20 * time.Second}
			jbURL := fmt.Sprintf("https://%s-dsn.algolia.net/1/indexes/%s/query", jbAlgoliaAppID, jbAlgoliaIndex)

			type discovery struct {
				set     string
				product string
				price   float64
				inStock bool
				tracked bool
			}
			var found []discovery
			seenJBTitle := map[string]bool{} // deduplicate JB Hi-Fi hits across suffix queries

			for _, s := range sets {
				for _, suffix := range standardProducts {
					name := s.Name + " " + suffix
					isTracked := false
					for k := range tracked {
						if strings.Contains(k, strings.ToLower(s.Name)) &&
							strings.Contains(k, strings.ToLower(suffix)) {
							isTracked = true
							break
						}
					}

					if isTracked {
						found = append(found, discovery{set: s.Name, product: name, tracked: true})
						continue
					}

					// Not tracked — check JB Hi-Fi
					body, _ := json.Marshal(jbAlgoliaRequest{Query: name, HitsPerPage: 5, Page: 0})
					req, _ := http.NewRequestWithContext(ctx, "POST", jbURL, strings.NewReader(string(body)))
					req.Header.Set("Content-Type", "application/json")
					req.Header.Set("x-algolia-api-key", jbAlgoliaAPIKey)
					req.Header.Set("x-algolia-application-id", jbAlgoliaAppID)
					resp, err := client.Do(req)
					if err != nil {
						continue
					}
					var result jbAlgoliaResponse
					_ = json.NewDecoder(resp.Body).Decode(&result)
					resp.Body.Close()

					for _, h := range result.Hits {
						if !isPokemonSealedGo(h.Title) {
							continue
						}
						if !strings.Contains(strings.ToLower(h.Title), strings.ToLower(s.Name)) {
							continue
						}
						if seenJBTitle[h.Title] {
							break
						}
						seenJBTitle[h.Title] = true
						inStock := h.Availability.OverallStatus == "InStock" || h.Availability.OverallStatus == "LimitedStock"
						found = append(found, discovery{
							set:     s.Name,
							product: h.Title,
							price:   h.Price,
							inStock: inStock,
						})
						break
					}
				}
			}

			// Print results
			fmt.Fprintln(cmd.OutOrStdout(), "\n=== TRACKED ===")
			var trackedCount int
			for _, f := range found {
				if f.tracked {
					fmt.Fprintf(cmd.OutOrStdout(), "  ✓ %s\n", f.product)
					trackedCount++
				}
			}

			fmt.Fprintln(cmd.OutOrStdout(), "\n=== FOUND ON JB HI-FI (not yet tracked) ===")
			var newCount int
			for _, f := range found {
				if !f.tracked && f.price > 0 {
					status := "out of stock"
					if f.inStock {
						status = "IN STOCK"
					}
					fmt.Fprintf(cmd.OutOrStdout(), "  + %-60s $%.2f NZD [%s]\n", f.product, f.price, status)
					newCount++
				}
			}
			if newCount == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "  (none — all recent sets are tracked)")
			}

			fmt.Fprintf(cmd.OutOrStdout(), "\nSummary: %d tracked, %d new on JB Hi-Fi\n", trackedCount, newCount)
			fmt.Fprintln(cmd.OutOrStdout(), "Run `pokemon-tracker retail-sync` to pull in new JB Hi-Fi products.")
			return nil
		},
	}

	cmd.Flags().IntVar(&months, "months", 18, "How many months back to look for sets")
	cmd.Flags().BoolVar(&includeUpcoming, "upcoming", true, "Include sets not yet released")
	return cmd
}

func fetchRecentSets(ctx context.Context, months int, includeUpcoming bool) ([]tcgSet, error) {
	client := &http.Client{Timeout: 20 * time.Second}
	cutoff := time.Now().AddDate(0, -months, 0)

	url := tcgIOBaseURL + "/sets?orderBy=-releaseDate&pageSize=50"
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "pokemon-tracker/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result tcgSetsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	var out []tcgSet
	for _, s := range result.Data {
		release, err := time.Parse("2006/01/02", s.ReleaseDate)
		if err != nil {
			continue
		}
		if !includeUpcoming && release.After(time.Now()) {
			continue
		}
		if release.Before(cutoff) {
			continue
		}
		// Only main series sets (skip Trainer Gallery, Promo, etc.)
		if strings.Contains(strings.ToLower(s.Name), "gallery") ||
			strings.Contains(strings.ToLower(s.Name), "promo") ||
			strings.Contains(strings.ToLower(s.Name), "energies") ||
			strings.Contains(strings.ToLower(s.Name), "mcdonald") {
			continue
		}
		out = append(out, s)
	}
	return out, nil
}
