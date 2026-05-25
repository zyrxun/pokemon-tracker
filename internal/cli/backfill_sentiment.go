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

func newBackfillSentimentCmd(flags *rootFlags) *cobra.Command {
	var weeks int
	var interval int
	var spendCapUSD float64

	cmd := &cobra.Command{
		Use:   "backfill-sentiment",
		Short: "Score historical Reddit sentiment for ranked products (look-ahead safe)",
		Long: `For each product × historical week, fetches Reddit posts that existed at that
point in time (using before=<epoch>) and scores them with Claude. Writes backdated
rows to sentiment_history so the chart history subcommand can plot them.

Skips weeks where a sentiment_history row already exists within ±3 days.
Estimated cost: ~$0.49 for 41 products × 12 weeks at $0.001/product.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			apiKey := os.Getenv("ANTHROPIC_API_KEY")
			if apiKey == "" {
				return fmt.Errorf("ANTHROPIC_API_KEY not set — add it to ~/.config/pokemon-tracker/env")
			}

			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			ctx := cmd.Context()

			// Check current month spend against cap
			spent, err := db.GetAPISpend(ctx, "anthropic")
			if err != nil {
				return fmt.Errorf("checking spend: %w", err)
			}
			if spent >= spendCapUSD {
				logf(flags, "anthropic spend cap reached: $%.4f / $%.2f this month — skipping backfill", spent, spendCapUSD)
				return nil
			}
			logf(flags, "anthropic spend this month: $%.4f / $%.2f", spent, spendCapUSD)

			// Deduplicate product names from latest listings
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
			logf(flags, "backfilling %d products × %d weeks (interval %d days)", len(products), weeks, interval)

			client := &http.Client{Timeout: 20 * time.Second}
			var scored, skipped, noData int

			for w := 1; w <= weeks; w++ {
				targetTime := time.Now().UTC().AddDate(0, 0, -(w * interval))
				targetEpoch := targetTime.Unix()
				weekLabel := targetTime.Format("2006-01-02")

				logf(flags, "\n=== Week -%d (%s, epoch %d) ===", w, weekLabel, targetEpoch)

				for _, product := range products {
					// Check spend cap
					spent, _ = db.GetAPISpend(ctx, "anthropic")
					if spent >= spendCapUSD {
						logf(flags, "spend cap hit ($%.4f) — stopping early", spent)
						goto done
					}

					// Skip if row already exists near this date
					exists, err := db.SentimentHistoryNearDate(ctx, product, targetTime, 3)
					if err != nil {
						logf(flags, "  [%s] %s: db check error: %v", weekLabel, truncate(product, 30), err)
						continue
					}
					if exists {
						logf(flags, "  [%s] %s: skip (row exists)", weekLabel, truncate(product, 30))
						skipped++
						continue
					}

					// Fetch historical Reddit posts (look-ahead safe)
					posts, err := fetchRedditPosts(ctx, client, product, targetEpoch)
					if err != nil {
						logf(flags, "  [%s] %s: reddit error: %v", weekLabel, truncate(product, 30), err)
						continue
					}
					if len(posts) == 0 {
						logf(flags, "  [%s] %s: no posts", weekLabel, truncate(product, 30))
						noData++
						continue
					}

					if flags.dryRun {
						logf(flags, "  [dry-run] [%s] %s: %d posts found", weekLabel, truncate(product, 30), len(posts))
						continue
					}

					// Score with Claude — pass nil history to avoid look-ahead leakage
					score, err := scoreWithClaude(ctx, client, apiKey, product, posts, nil, nil)
					if err != nil {
						logf(flags, "  [%s] %s: claude error: %v", weekLabel, truncate(product, 30), err)
						continue
					}

					if err := db.InsertSentimentHistoryAt(ctx, product, score, len(posts), targetEpoch, targetTime); err != nil {
						logf(flags, "  [%s] %s: db insert error: %v", weekLabel, truncate(product, 30), err)
						continue
					}

					if _, err := db.AddAPISpend(ctx, "anthropic", costPerProduct); err != nil {
						logf(flags, "warning: spend tracking failed: %v", err)
					}

					logf(flags, "  [%s] %s: %.2f (%s) — %d posts", weekLabel, truncate(product, 30), score, sentimentLabel(score), len(posts))
					scored++

					// Haiku free tier: 5 req/min → 13s between calls
					time.Sleep(13 * time.Second)
				}
			}

		done:
			finalSpend, _ := db.GetAPISpend(ctx, "anthropic")
			if flags.dryRun {
				logf(flags, "\n[dry-run] would score %d product-week pairs (skipped %d existing, %d no data)",
					len(products)*weeks-skipped-noData, skipped, noData)
			} else {
				logf(flags, "\nbackfill complete: %d scored, %d skipped, %d no data | spend: $%.4f / $%.2f",
					scored, skipped, noData, finalSpend, spendCapUSD)
			}
			return nil
		},
	}

	cmd.Flags().IntVar(&weeks, "weeks", 12, "Number of weeks to backfill")
	cmd.Flags().IntVar(&interval, "interval", 7, "Days between historical snapshots")
	cmd.Flags().Float64Var(&spendCapUSD, "spend-cap", sentimentSpendCap, "Monthly Claude API spend cap in USD")
	return cmd
}
