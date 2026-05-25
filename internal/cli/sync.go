// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"pokemon-tracker/internal/store"

	"github.com/spf13/cobra"
)

type rawBoxListing struct {
	ProductID    string  `json:"product_id"`
	ProductName  string  `json:"product_name"`
	Source       string  `json:"source"`
	PriceNZD     float64 `json:"price_nzd"`
	PriceUSD     float64 `json:"price_usd"`
	PriceEUR     float64 `json:"price_eur"`
	Velocity     float64 `json:"velocity"`
	SellerCount  int     `json:"seller_count"`
	TotalQty     int     `json:"total_qty"`
	RetailGapPct float64 `json:"retail_gap_pct"`
	Score        float64 `json:"score"`
	SnappedAt    string  `json:"snapped_at"`
}

type envelope struct {
	Results json.RawMessage `json:"results"`
}

func parseListings(data []byte, fxRate float64) ([]store.BoxListing, error) {
	// Try envelope format first
	var env envelope
	if json.Unmarshal(data, &env) == nil && len(env.Results) > 0 {
		data = env.Results
	}
	var raw []rawBoxListing
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	out := make([]store.BoxListing, 0, len(raw))
	for _, r := range raw {
		priceNZD := r.PriceNZD
		if priceNZD == 0 && r.PriceUSD > 0 {
			priceNZD = r.PriceUSD * fxRate
		}
		if priceNZD == 0 && r.PriceEUR > 0 {
			priceNZD = r.PriceEUR * fxRate
		}
		if priceNZD == 0 {
			continue
		}
		out = append(out, store.BoxListing{
			ProductID:    r.ProductID,
			ProductName:  r.ProductName,
			Source:       r.Source,
			PriceNZD:     priceNZD,
			Velocity:     r.Velocity,
			SellerCount:  r.SellerCount,
			TotalQty:     r.TotalQty,
			RetailGapPct: r.RetailGapPct,
			Score:        r.Score,
			SnappedAt:    r.SnappedAt,
		})
	}
	return out, nil
}

func defaultSources() []store.SourceRow {
	home, _ := os.UserHomeDir()
	lib := filepath.Join(home, "printing-press", "library")
	return []store.SourceRow{
		{Name: "tcgplayer", BinaryPath: filepath.Join(lib, "tcgplayer", "tcgplayer-pp-cli"), Enabled: true, FXRate: 1.65},
		{Name: "cardmarket", BinaryPath: filepath.Join(lib, "cardmarket", "cardmarket-pp-cli"), Enabled: true, FXRate: 1.78},
		{Name: "trademe", BinaryPath: filepath.Join(lib, "trademe", "trademe-pp-cli"), Enabled: true, FXRate: 1.0},
		{Name: "pokemoncenter", BinaryPath: filepath.Join(lib, "pokemoncenter", "pokemoncenter-pp-cli"), Enabled: true, FXRate: 1.65},
	}
}

func seedSources(ctx context.Context, db *store.Store) error {
	existing, err := db.GetSources(ctx)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return nil
	}
	for _, s := range defaultSources() {
		if err := db.UpsertSource(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

func fxRateForSource(name string) float64 {
	switch name {
	case "tcgplayer":
		if v := os.Getenv("USD_NZD_RATE"); v != "" {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				return f
			}
		}
	case "cardmarket":
		if v := os.Getenv("EUR_NZD_RATE"); v != "" {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				return f
			}
		}
	}
	return 0
}

func newSyncCmd(flags *rootFlags) *cobra.Command {
	var liveFX bool
	var since string

	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Pull export-ranking from each source CLI and store BoxListings",
		Long:  "Executes export-ranking --agent --since <window> on each enabled source CLI, parses the BoxListing JSON, and inserts rows into the local SQLite store.",
		Example: strings.TrimSpace(`
  pokemon-tracker sync
  pokemon-tracker sync --since 48h --dry-run
  pokemon-tracker sync --live-fx`),
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			if err := seedSources(cmd.Context(), db); err != nil {
				return fmt.Errorf("seeding sources: %w", err)
			}

			sources, err := db.GetSources(cmd.Context())
			if err != nil {
				return fmt.Errorf("loading sources: %w", err)
			}

			if flags.dryRun {
				for _, s := range sources {
					if !s.Enabled {
						continue
					}
					rate := s.FXRate
					if r := fxRateForSource(s.Name); r > 0 {
						rate = r
					}
					fmt.Fprintf(cmd.OutOrStdout(), "[dry-run] would exec: %s export-ranking --since %s --agent",
						s.BinaryPath, since)
					if rate != 1.0 {
						fmt.Fprintf(cmd.OutOrStdout(), " --fx-rate %.4f", rate)
					}
					fmt.Fprintln(cmd.OutOrStdout())
				}
				return nil
			}

			var successCount int
			for _, s := range sources {
				if !s.Enabled {
					continue
				}
				rate := s.FXRate
				if r := fxRateForSource(s.Name); r > 0 {
					rate = r
				}

				argv := []string{"export-ranking", "--since", since, "--agent"}
				if rate != 1.0 && s.Name != "trademe" {
					argv = append(argv, "--fx-rate", fmt.Sprintf("%.4f", rate))
				}

				logf(flags, "syncing %s...", s.Name)
				out, err := exec.CommandContext(cmd.Context(), s.BinaryPath, argv...).Output()
				if err != nil {
					fmt.Fprintf(os.Stderr, "warning: %s failed: %v\n", s.Name, err)
					continue
				}

				listings, err := parseListings(out, rate)
				if err != nil {
					fmt.Fprintf(os.Stderr, "warning: %s parse error: %v\n", s.Name, err)
					continue
				}
				if len(listings) == 0 {
					fmt.Fprintf(os.Stderr, "warning: %s returned 0 listings\n", s.Name)
					continue
				}

				for _, l := range listings {
					if l.Source == "" {
						l.Source = s.Name
					}
					if err := db.InsertListing(cmd.Context(), l); err != nil {
						fmt.Fprintf(os.Stderr, "warning: insert failed for %s/%s: %v\n", s.Name, l.ProductID, err)
					}
				}
				logf(flags, "  %s: %d listings stored", s.Name, len(listings))
				successCount++
			}

			if successCount == 0 {
				return fmt.Errorf("all sources failed — no data stored")
			}
			logf(flags, "sync complete (%d sources succeeded)", successCount)
			return nil
		},
	}
	cmd.Flags().BoolVar(&liveFX, "live-fx", false, "Fetch live FX rates from frankfurter.app before syncing")
	cmd.Flags().StringVar(&since, "since", "24h", "Lookback window passed to source CLIs")
	return cmd
}
