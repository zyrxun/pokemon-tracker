// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"pokemon-tracker/internal/store"

	"github.com/spf13/cobra"
)

const (
	// NOT YET TUNED — revisit after accumulating ≥30d of price history.
	divergenceOpportunityThreshold = 0.4
	supplyRisingThreshold          = 0.25
	velocityLowThreshold           = 5.0
	minPriceHistoryPoints          = 5
	hypeMinSentiment               = 0.65 // raised from 0.3 — only genuinely viral products qualify
	topNForDropAlerts              = 5    // new_drop / restock / back_in_stock only fire for top-N
)

type pushoverPayload struct {
	Token    string `json:"token"`
	User     string `json:"user"`
	Title    string `json:"title"`
	Message  string `json:"message"`
	Priority int    `json:"priority"`
}

func sendPushover(payload pushoverPayload) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Post(
		"https://api.pushover.net/1/messages.json",
		"application/json",
		bytes.NewReader(data),
	)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("pushover returned %d", resp.StatusCode)
	}
	return nil
}

func newAlertCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "alert",
		Short: "Check alert rules and send Pushover notifications for triggered signals",
		Long: `Applies three alert rules against the latest synced data:
  price_drop  — price dropped >10% vs 7-day average (priority 0)
  trend_spike — velocity >15% (priority 1)
  arbitrage   — retail_gap_pct >20% (priority 1)

Alerts are deduplicated: same (product_id, alert_type) fires at most once per 24 hours.
Set PUSHOVER_TOKEN and PUSHOVER_USER env vars for delivery. Use --dry-run to preview.`,
		Example: strings.TrimSpace(`
  pokemon-tracker alert
  pokemon-tracker alert --dry-run`),
		RunE: func(cmd *cobra.Command, args []string) error {
			token := os.Getenv("PUSHOVER_TOKEN")
			user := os.Getenv("PUSHOVER_USER")
			if !flags.dryRun && (token == "" || user == "") {
				return fmt.Errorf("PUSHOVER_TOKEN and PUSHOVER_USER must be set (or use --dry-run)")
			}

			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			listings, err := db.GetLatestListings(cmd.Context())
			if err != nil {
				return fmt.Errorf("loading listings: %w", err)
			}

			watchlist, err := db.GetWatchlist(cmd.Context())
			if err != nil {
				return fmt.Errorf("loading watchlist: %w", err)
			}

			// Build watched set (product_name -> row)
			watched := map[string]store.WatchlistRow{}
			for _, w := range watchlist {
				if w.Enabled {
					watched[strings.ToLower(w.ProductName)] = w
				}
			}

			type alert struct {
				listing             store.BoxListing
				alertType           string
				message             string
				priority            int
				sentimentAtAlert    float64
				divergenceAtAlert   float64
				velocityAtAlert     float64
				supplyRisingAtAlert bool
				sentimentDelta      float64
				currentPrice        float64
			}
			var triggered []alert

			// Aggregate per product_name for rule evaluation
			byName := map[string][]store.BoxListing{}
			for _, l := range listings {
				byName[l.ProductName] = append(byName[l.ProductName], l)
			}

			for name, group := range byName {
				w, isWatched := watched[strings.ToLower(name)]
				_ = w

				// Pick representative listing (lowest price)
				best := group[0]
				for _, l := range group[1:] {
					if l.PriceNZD < best.PriceNZD && l.PriceNZD > 0 {
						best = l
					}
				}

				// Avg velocity
				var velSum float64
				for _, l := range group {
					velSum += l.Velocity
				}
				avgVel := velSum / float64(len(group))

				// Avg retail gap
				var rgSum float64
				for _, l := range group {
					rgSum += l.RetailGapPct
				}
				avgRG := rgSum / float64(len(group))

				// Rule: trend_spike (all products, not just watched)
				if avgVel > 15 {
					triggered = append(triggered, alert{
						listing:   best,
						alertType: "trend_spike",
						message:   fmt.Sprintf("%s is heating up — %.1f%% price velocity across sources", name, avgVel),
						priority:  1,
					})
				}

				// Rule: arbitrage (all products)
				if avgRG > 20 {
					triggered = append(triggered, alert{
						listing:   best,
						alertType: "arbitrage",
						message:   fmt.Sprintf("%s is trading %.1f%% above retail on TradeMe — arbitrage opportunity", name, avgRG),
						priority:  1,
					})
				}

				// Rule: price_drop (watchlisted only)
				if isWatched {
					avg7d, err := db.Avg7dPrice(cmd.Context(), best.ProductID)
					if err == nil && avg7d > 0 {
						dropPct := (avg7d - best.PriceNZD) / avg7d * 100
						if dropPct > 10 {
							triggered = append(triggered, alert{
								listing:   best,
								alertType: "price_drop",
								message:   fmt.Sprintf("%s dropped %.1f%% — now $%.2f NZD (7d avg $%.2f)", name, dropPct, best.PriceNZD, avg7d),
								priority:  0,
							})
						}
					}
				}
			}

			// Build ranked list + top-N name sets for drop/stock alerts
			ranked := computeRanking(listings)

			// Enrich retail gap using NZ JB Hi-Fi / Warehouse prices before ranking top-5
			latestStock, err := db.GetAllLatestRetailStock(cmd.Context())
			if err != nil {
				fmt.Fprintf(os.Stderr, "warning: loading retail stock: %v\n", err)
			}
			enrichNZRetailGap(ranked, latestStock)

			top5Names := make([]string, 0, topNForDropAlerts)
			for i, r := range ranked {
				if i >= topNForDropAlerts {
					break
				}
				top5Names = append(top5Names, r.ProductName)
			}

			inStockNames := map[string]bool{}
			for _, r := range latestStock {
				if r.InStock {
					inStockNames[strings.ToLower(r.ProductName)] = true
				}
			}

			// Load trained model weights if available (nil = no model yet, scoring degrades gracefully)
			home, _ := os.UserHomeDir()
			model, _ := loadModelWeights(filepath.Join(home, ".config", "pokemon-tracker", "model_weights.json"))

			// Rule: hype_spike — divergence signal: sentiment vs price z-score
			// Only fires when the product is currently in stock at retail.
			sentimentMap, sentErr := db.GetAllSentiment(cmd.Context())
			if sentErr != nil {
				fmt.Fprintf(os.Stderr, "warning: loading sentiment: %v\n", sentErr)
			}
			for sentName, sentScore := range sentimentMap {
				if sentScore < hypeMinSentiment {
					continue
				}
				group, ok := byName[sentName]
				if !ok {
					continue
				}
				if !inStockNames[strings.ToLower(sentName)] {
					logf(flags, "skipping hype_spike for %q — not in stock at retail", sentName)
					continue
				}

				history, _ := db.PriceHistory(cmd.Context(), sentName, 90)
				if len(history) < minPriceHistoryPoints {
					// Suppress — divergence would collapse to raw sentScore, causing false positives
					triggered = append(triggered, alert{
						listing:   lowestPrice(group),
						alertType: "hype_spike",
						message:   fmt.Sprintf("%s — sentiment %.2f (DATA_INSUFFICIENT: need ≥%d price snapshots, have %d)", sentName, sentScore, minPriceHistoryPoints, len(history)),
						priority:  -1,
					})
					continue
				}

				priceZ := computePriceZScore(history)
				// NOT YET TUNED — formula changed in v2 (sentScore - clamp(price_z,-2,2) doubles
				// price_z contribution vs v1). Revisit after accumulating ≥30d of price history.
				divergence := sentScore - clamp(priceZ, -2, 2)

				supply, _ := db.SupplyHistory(cmd.Context(), sentName, 7)
				supplyRising := supplyDeltaPct(supply) > supplyRisingThreshold
				avgVel := velocityFor(group)

				// Sentiment momentum: rising sentiment boosts divergence, falling penalises.
				delta, _, hasDelta, _ := db.GetSentimentDelta(cmd.Context(), sentName, 7)
				if !hasDelta {
					delta = 0
				}
				momentumBoost := clamp(delta*0.5, -0.3, 0.3)
				adjustedDivergence := divergence + momentumBoost

				var tag string
				var priority int
				switch {
				case adjustedDivergence > divergenceOpportunityThreshold && !supplyRising && avgVel > velocityLowThreshold:
					tag = "NOT PRICED IN"
					priority = 1
				case adjustedDivergence > divergenceOpportunityThreshold && !supplyRising:
					tag = "NOT PRICED IN (low vol)"
					priority = 0
				case adjustedDivergence > divergenceOpportunityThreshold && supplyRising:
					tag = "HOT but supply rising"
					priority = 0
				case adjustedDivergence >= 0:
					tag = "PRICED IN"
					priority = 0
				default:
					tag = "DISTRIBUTION"
					priority = 0
				}

				momentumTag, deltaStr := "", ""
				if hasDelta {
					deltaStr = fmt.Sprintf(" (%+.2f vs 7d ago)", delta)
					switch {
					case delta > 0.2:
						momentumTag = " RISING"
					case delta < -0.2:
						momentumTag = " FALLING"
						if priority > 0 {
							priority--
						}
					}
				}

				msg := fmt.Sprintf("%s — sentiment %.2f%s, divergence %+.2f (%s%s)",
					sentName, sentScore, deltaStr, adjustedDivergence, tag, momentumTag)

				if model != nil {
					prob := spikeProbability(model, sentScore, adjustedDivergence, avgVel, supplyRising, delta)
					msg += fmt.Sprintf(", spike prob: %.0f%%", prob*100)
					if prob < 0.3 && priority > 0 {
						priority--
					}
				}

				triggered = append(triggered, alert{
					listing:             lowestPrice(group),
					alertType:           "hype_spike",
					message:             msg,
					priority:            priority,
					sentimentAtAlert:    sentScore,
					divergenceAtAlert:   adjustedDivergence,
					velocityAtAlert:     avgVel,
					supplyRisingAtAlert: supplyRising,
					sentimentDelta:      delta,
					currentPrice:        lowestPrice(group).PriceNZD,
				})
			}

			// Rule: back_in_stock — top-5 ranked box just came back in stock at retail
			for _, r := range latestStock {
				if !r.InStock {
					continue
				}
				// Check alias first, fall back to fuzzy match
				var matchedName string
				if canonical, ok, _ := db.ResolveAlias(cmd.Context(), r.ProductName); ok {
					for _, n := range top5Names {
						if strings.EqualFold(n, canonical) {
							matchedName = n
							break
						}
					}
				} else {
					matchedName, _ = bestMatch(r.ProductName, top5Names)
				}
				if matchedName == "" {
					continue
				}
				wasOut, err := db.PreviousRetailStockStatus(cmd.Context(), r.ProductName, r.Site)
				if err != nil || wasOut {
					continue
				}
				triggered = append(triggered, alert{
					listing: store.BoxListing{
						ProductID:   r.Site + ":" + r.ProductName,
						ProductName: matchedName,
						Source:      r.Site,
						PriceNZD:    r.PriceNZD,
					},
					alertType: "back_in_stock",
					message:   fmt.Sprintf("%s back in stock at %s — $%.2f NZD (retail) %s", matchedName, r.Site, r.PriceNZD, r.URL),
					priority:  1,
				})
			}

			// Rule: new_drop / restock from Pokemon Center drop_listings (last 24h, top-5 only)
			cutoff := time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
			drops, err := db.GetRecentDrops(cmd.Context(), cutoff)
			if err != nil {
				fmt.Fprintf(os.Stderr, "warning: loading drops: %v\n", err)
			}
			for _, d := range drops {
				matched, _ := bestMatch(d.Name, top5Names)
				if matched == "" {
					logf(flags, "skipping drop %q — not in top %d", d.Name, topNForDropAlerts)
					continue
				}
				triggered = append(triggered, alert{
					listing: store.BoxListing{
						ProductID:   d.SKU,
						ProductName: d.Name,
						Source:      d.Source,
						PriceNZD:    d.PriceNZD,
					},
					alertType: d.EventType,
					message:   fmt.Sprintf("Pokemon Center %s: %s — $%.2f USD ($%.2f NZD est.) %s", d.EventType, d.Name, d.PriceUSD, d.PriceNZD, d.URL),
					priority:  1,
				})
			}

			if len(triggered) == 0 {
				logf(flags, "no alerts triggered")
				return nil
			}

			var sent int
			for _, a := range triggered {
				if a.priority < 0 {
					logf(flags, "suppressed %s/%s: %s", a.listing.ProductName, a.alertType, a.message)
					continue
				}
				alreadySent, err := db.AlertSentWithin24h(cmd.Context(), a.listing.ProductID, a.alertType)
				if err != nil {
					fmt.Fprintf(os.Stderr, "warning: dedup check failed: %v\n", err)
				}
				if alreadySent {
					logf(flags, "skipping %s/%s (already sent within 24h)", a.listing.ProductName, a.alertType)
					continue
				}

				payload := pushoverPayload{
					Token:    token,
					User:     user,
					Title:    a.listing.ProductName,
					Message:  a.message,
					Priority: a.priority,
				}

				if flags.dryRun {
					data, _ := json.MarshalIndent(payload, "", "  ")
					fmt.Fprintf(cmd.OutOrStdout(), "[dry-run] would send:\n%s\n\n", data)
				} else {
					if err := sendPushover(payload); err != nil {
						fmt.Fprintf(os.Stderr, "warning: pushover failed for %s: %v\n", a.listing.ProductName, err)
						continue
					}
					if err := db.InsertAlertLog(cmd.Context(), a.listing.ProductID, a.alertType, a.message); err != nil {
						fmt.Fprintf(os.Stderr, "warning: alert log insert failed: %v\n", err)
					}
					if a.alertType == "hype_spike" {
						sr := 0
						if a.supplyRisingAtAlert {
							sr = 1
						}
						_ = db.InsertSignalOutcome(cmd.Context(), store.SignalOutcomeRow{
							ProductName:           a.listing.ProductName,
							AlertType:             a.alertType,
							PriceAtAlert:          a.currentPrice,
							SentimentAtAlert:      a.sentimentAtAlert,
							DivergenceAtAlert:     a.divergenceAtAlert,
							VelocityAtAlert:       a.velocityAtAlert,
							SupplyRisingAtAlert:   sr,
							SentimentDeltaAtAlert: a.sentimentDelta,
						})
					}
					logf(flags, "sent %s alert for %s", a.alertType, a.listing.ProductName)
				}
				sent++
			}

			if !flags.dryRun {
				logf(flags, "%d alert(s) sent", sent)
			}
			return nil
		},
	}
	return cmd
}

func lowestPrice(group []store.BoxListing) store.BoxListing {
	best := group[0]
	for _, l := range group[1:] {
		if l.PriceNZD < best.PriceNZD && l.PriceNZD > 0 {
			best = l
		}
	}
	return best
}

func velocityFor(group []store.BoxListing) float64 {
	var sum float64
	for _, l := range group {
		sum += l.Velocity
	}
	return sum / float64(len(group))
}

func supplyDeltaPct(supply []store.SupplyPoint) float64 {
	if len(supply) < 2 {
		return 0.0
	}
	first := float64(supply[0].TotalQty)
	last := float64(supply[len(supply)-1].TotalQty)
	if first == 0 {
		return 0.0
	}
	return (last - first) / first
}

func computePriceZScore(history []store.PricePoint) float64 {
	prices := make([]float64, len(history))
	for i, p := range history {
		prices[i] = p.PriceNZD
	}
	// Median
	sorted := make([]float64, len(prices))
	copy(sorted, prices)
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j] < sorted[i] {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}
	n := len(sorted)
	var median float64
	if n%2 == 0 {
		median = (sorted[n/2-1] + sorted[n/2]) / 2
	} else {
		median = sorted[n/2]
	}
	// Stddev
	var variance float64
	for _, p := range prices {
		d := p - median
		variance += d * d
	}
	stddev := math.Sqrt(variance / float64(len(prices)))
	if stddev == 0 {
		return 0
	}
	current := prices[len(prices)-1]
	return (current - median) / stddev
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
