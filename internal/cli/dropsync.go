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

type rawDropListing struct {
	SKU        string  `json:"sku"`
	Name       string  `json:"name"`
	Source     string  `json:"source"`
	URL        string  `json:"url"`
	Available  bool    `json:"available"`
	PriceUSD   float64 `json:"price_usd"`
	EventType  string  `json:"event_type"`
	DetectedAt string  `json:"detected_at"`
}

func newDropSyncCmd(flags *rootFlags) *cobra.Command {
	var since string

	cmd := &cobra.Command{
		Use:   "drop-sync",
		Short: "Pull Pokemon Center drop events and store for new_drop alerts",
		Long: `Calls pokemoncenter-pp-cli export-drops and stores DropListing events into the
local drop_listings table. Run 'alert' afterward to send Pushover notifications
for new_drop and restock events.`,
		Example: strings.TrimSpace(`
  pokemon-tracker drop-sync
  pokemon-tracker drop-sync --since 48h --dry-run`),
		RunE: func(cmd *cobra.Command, args []string) error {
			home, _ := os.UserHomeDir()
			binary := filepath.Join(home, "printing-press", "library", "pokemoncenter", "pokemoncenter-pp-cli")

			argv := []string{"export-drops", "--since", since, "--agent"}

			if flags.dryRun {
				fmt.Fprintf(cmd.OutOrStdout(), "[dry-run] would exec: %s %s\n", binary, strings.Join(argv, " "))
				return nil
			}

			logf(flags, "syncing Pokemon Center drops...")
			out, err := exec.CommandContext(cmd.Context(), binary, argv...).Output()
			if err != nil {
				return fmt.Errorf("pokemoncenter-pp-cli export-drops: %w", err)
			}

			var raw []rawDropListing
			if err := json.Unmarshal(out, &raw); err != nil {
				return fmt.Errorf("parsing drop listings: %w", err)
			}
			if len(raw) == 0 {
				logf(flags, "no new drops in the last %s", since)
				return nil
			}

			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			const fxRate = 1.65
			var stored int
			for _, r := range raw {
				d := store.DropListing{
					SKU:        r.SKU,
					Name:       r.Name,
					Source:     "pokemoncenter",
					URL:        r.URL,
					Available:  r.Available,
					PriceUSD:   r.PriceUSD,
					PriceNZD:   r.PriceUSD * fxRate,
					EventType:  r.EventType,
					DetectedAt: r.DetectedAt,
				}
				if err := db.InsertDropListing(cmd.Context(), d); err != nil {
					fmt.Fprintf(os.Stderr, "warning: insert failed for %s: %v\n", r.SKU, err)
					continue
				}
				stored++
			}
			logf(flags, "drop-sync: %d events stored", stored)
			return nil
		},
	}
	cmd.Flags().StringVar(&since, "since", "24h", "Lookback window passed to pokemoncenter-pp-cli")
	return cmd
}
