// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"fmt"
	"os"
	"time"

	"pokemon-tracker/internal/store"

	"github.com/spf13/cobra"
)

func newOutcomeCheckCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "outcome-check",
		Short: "Label hype_spike alert outcomes 7 days after firing (true/false positive)",
		Long: `For each pending signal_outcome row older than 7 days, computes the average
price in the 7-day window following the alert and labels it:
  true_positive  — avg price rose >10% vs price_at_alert
  false_positive — price did not rise enough

Results accumulate in signal_outcomes and feed train-model once 30+ rows exist.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			pending, err := db.GetPendingOutcomes(cmd.Context(), 7)
			if err != nil {
				return fmt.Errorf("loading pending outcomes: %w", err)
			}
			if len(pending) == 0 {
				logf(flags, "no pending outcomes to check (need alerted_at ≥7 days ago)")
				return nil
			}

			var checked int
			for _, row := range pending {
				beforeAt, err := add7Days(row.AlertedAt)
				if err != nil {
					logf(flags, "  %s: bad alerted_at %q — skipping", row.ProductName, row.AlertedAt)
					continue
				}

				avg7d, err := db.AvgPriceInWindow(cmd.Context(), row.ProductName, row.AlertedAt, beforeAt)
				if err != nil || avg7d == 0 {
					logf(flags, "  %s: no price data in 7d window — skipping", truncate(row.ProductName, 40))
					continue
				}

				var changePct float64
				if row.PriceAtAlert > 0 {
					changePct = (avg7d - row.PriceAtAlert) / row.PriceAtAlert * 100
				}
				label := 0
				verdict := "false_positive"
				if changePct > 10 {
					label = 1
					verdict = "TRUE_POSITIVE"
				}

				if !flags.dryRun {
					if err := db.UpdateOutcome(cmd.Context(), row.ID, label, avg7d); err != nil {
						fmt.Fprintf(os.Stderr, "warning: updating outcome %d: %v\n", row.ID, err)
						continue
					}
				}
				logf(flags, "  %s: $%.2f → $%.2f (%+.1f%%) → %s%s",
					truncate(row.ProductName, 40), row.PriceAtAlert, avg7d, changePct, verdict,
					dryRunSuffix(flags))
				checked++
			}

			logf(flags, "outcome-check complete: %d/%d rows checked%s", checked, len(pending), dryRunSuffix(flags))
			return nil
		},
	}
	return cmd
}

func add7Days(alertedAt string) (string, error) {
	formats := []string{"2006-01-02 15:04:05", time.RFC3339}
	for _, f := range formats {
		if t, err := time.Parse(f, alertedAt); err == nil {
			return t.Add(7 * 24 * time.Hour).Format("2006-01-02 15:04:05"), nil
		}
	}
	return "", fmt.Errorf("unrecognised time format: %s", alertedAt)
}

func dryRunSuffix(flags *rootFlags) string {
	if flags.dryRun {
		return " [dry-run]"
	}
	return ""
}
