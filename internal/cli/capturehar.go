// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

var harSites = []string{"kmart", "farmers", "mightyape", "pokemoncenter"}

func harPath(site string) string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "pokemon-tracker", "har", site+".har")
}

func newCaptureHarCmd(flags *rootFlags) *cobra.Command {
	var site string

	cmd := &cobra.Command{
		Use:   "capture-har",
		Short: "Open a browser session to capture cookies for blocked retail sites",
		Long: `Opens a real Chromium window for the given site, records all network traffic as a
HAR file, and saves it to ~/.config/pokemon-tracker/har/<site>.har. Browse to the
Pokemon section, then close the window when done. retail-sync will automatically
use the saved cookies until they expire (typically 1–7 days).

For pokemoncenter: browse through each category page (booster-packs, booster-box,
booster-boxes, tins, collections, special-collections, premium-collections,
theme-decks, battle-decks, trainer-toolkits, elite-trainer-box) then press Enter.
The scraper extracts JSON-LD product data directly from the HAR HTML responses.

Supported sites: kmart, farmers, mightyape, pokemoncenter`,
		Example: strings.TrimSpace(`
  pokemon-tracker capture-har --site kmart
  pokemon-tracker capture-har --site farmers
  pokemon-tracker capture-har --site mightyape
  pokemon-tracker capture-har --site pokemoncenter`),
		RunE: func(cmd *cobra.Command, args []string) error {
			valid := map[string]bool{"kmart": true, "farmers": true, "mightyape": true, "pokemoncenter": true}
			if !valid[site] {
				return fmt.Errorf("unsupported site %q — choose from: %s", site, strings.Join(harSites, ", "))
			}

			scrDir := scraperDir()
			nodeCmd := exec.CommandContext(cmd.Context(), "node",
				filepath.Join(scrDir, "scrape.js"), "capture-har", site)
			nodeCmd.Env = append(os.Environ(), "NODE_NO_WARNINGS=1")
			// Pipe stdin so the user's Enter keypress reaches Node.js
			nodeCmd.Stdin = os.Stdin
			nodeCmd.Stdout = os.Stderr // progress lines go to stderr; HAR path printed below
			nodeCmd.Stderr = os.Stderr

			if err := nodeCmd.Run(); err != nil {
				return fmt.Errorf("capture-har failed: %w", err)
			}

			harFile := harPath(site)
			fmt.Fprintf(cmd.OutOrStdout(), "HAR saved: %s\n", harFile)
			fmt.Fprintf(cmd.OutOrStdout(), "Run `pokemon-tracker retail-sync --sites %s` to use it.\n", site)
			return nil
		},
	}

	cmd.Flags().StringVar(&site, "site", "", "Site to capture (kmart, farmers, mightyape, pokemoncenter)")
	_ = cmd.MarkFlagRequired("site")
	return cmd
}

// HarFilePath returns the HAR path for a site (used by retail-sync).
func HarFilePath(site string) string {
	return harPath(site)
}
