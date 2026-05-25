// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"text/tabwriter"

	"pokemon-tracker/internal/store"

	"github.com/spf13/cobra"
)

type rankedBox struct {
	Rank           int     `json:"rank"`
	ProductName    string  `json:"product_name"`
	Sources        string  `json:"sources"`
	AvgPriceNZD    float64 `json:"avg_price_nzd"`
	Score          float64 `json:"score"`
	Velocity       float64 `json:"velocity"`
	SellerCount    int     `json:"seller_count"`
	RetailGapPct   float64 `json:"retail_gap_pct"`
	EbayListings   int     `json:"ebay_listings"`
}

func minMax(vals []float64) (float64, float64) {
	if len(vals) == 0 {
		return 0, 1
	}
	mn, mx := vals[0], vals[0]
	for _, v := range vals[1:] {
		if v < mn {
			mn = v
		}
		if v > mx {
			mx = v
		}
	}
	return mn, mx
}

func normalize(v, mn, mx float64) float64 {
	if mx == mn {
		return 0
	}
	return (v - mn) / (mx - mn)
}

func computeRanking(listings []store.BoxListing) []rankedBox {
	// Aggregate per product_name across all sources
	type agg struct {
		sources      map[string]bool
		prices       []float64
		velocities   []float64
		sellerCounts []int
		retailGaps   []float64
	}
	byName := map[string]*agg{}
	for _, l := range listings {
		a, ok := byName[l.ProductName]
		if !ok {
			a = &agg{sources: map[string]bool{}}
			byName[l.ProductName] = a
		}
		a.sources[l.Source] = true
		if l.PriceNZD > 0 {
			a.prices = append(a.prices, l.PriceNZD)
		}
		a.velocities = append(a.velocities, l.Velocity)
		a.sellerCounts = append(a.sellerCounts, l.SellerCount)
		a.retailGaps = append(a.retailGaps, l.RetailGapPct)
	}

	type rawScore struct {
		name        string
		avgPrice    float64
		velocity    float64
		sellerCount float64
		retailGap   float64
		sources     []string
	}

	var all []rawScore
	for name, a := range byName {
		var priceSum, velSum, scSum, rgSum float64
		for _, p := range a.prices {
			priceSum += p
		}
		for _, v := range a.velocities {
			velSum += v
		}
		for _, c := range a.sellerCounts {
			scSum += float64(c)
		}
		for _, g := range a.retailGaps {
			rgSum += g
		}
		n := float64(len(a.velocities))
		if n == 0 {
			n = 1
		}
		srcs := make([]string, 0, len(a.sources))
		for k := range a.sources {
			srcs = append(srcs, k)
		}
		sort.Strings(srcs)
		avg := 0.0
		if len(a.prices) > 0 {
			avg = priceSum / float64(len(a.prices))
		}
		all = append(all, rawScore{
			name:        name,
			avgPrice:    avg,
			velocity:    velSum / n,
			sellerCount: scSum / n,
			retailGap:   rgSum / n,
			sources:     srcs,
		})
	}

	vels := make([]float64, len(all))
	scs := make([]float64, len(all))
	rgs := make([]float64, len(all))
	for i, r := range all {
		vels[i] = r.velocity
		scs[i] = r.sellerCount
		rgs[i] = r.retailGap
	}
	velMin, velMax := minMax(vels)
	scMin, scMax := minMax(scs)
	rgMin, rgMax := minMax(rgs)

	ranked := make([]rankedBox, len(all))
	for i, r := range all {
		score := 0.45*normalize(r.sellerCount, scMin, scMax) +
			0.35*normalize(r.velocity, velMin, velMax) +
			0.20*normalize(r.retailGap, rgMin, rgMax)
		ranked[i] = rankedBox{
			ProductName:  r.name,
			Sources:      strings.Join(r.sources, ","),
			AvgPriceNZD:  math.Round(r.avgPrice*100) / 100,
			Score:        math.Round(score*1000) / 1000,
			Velocity:     math.Round(r.velocity*100) / 100,
			SellerCount:  int(math.Round(r.sellerCount)),
			RetailGapPct: math.Round(r.retailGap*100) / 100,
		}
	}
	sort.Slice(ranked, func(i, j int) bool { return ranked[i].Score > ranked[j].Score })
	for i := range ranked {
		ranked[i].Rank = i + 1
	}
	return ranked
}

// enrichNZRetailGap fills in RetailGapPct from NZ retail_stock prices for any
// ranked box that still has 0 (meaning TCGPlayer didn't have a US MSRP for it).
// It fuzzy-matches product names against JB Hi-Fi / Warehouse stock names.
func enrichNZRetailGap(ranked []rankedBox, retail []store.RetailStockRow) {
	// Collect in-stock retail names and prices (lowest price per name)
	bestRetailPrice := map[string]float64{}
	for _, r := range retail {
		if !r.InStock || r.PriceNZD <= 0 {
			continue
		}
		existing, ok := bestRetailPrice[r.ProductName]
		if !ok || r.PriceNZD < existing {
			bestRetailPrice[r.ProductName] = r.PriceNZD
		}
	}
	if len(bestRetailPrice) == 0 {
		return
	}
	retailNames := make([]string, 0, len(bestRetailPrice))
	for name := range bestRetailPrice {
		retailNames = append(retailNames, name)
	}

	for i := range ranked {
		if ranked[i].RetailGapPct != 0 {
			continue // keep TCGPlayer's value if it has one
		}
		match, score := bestMatch(ranked[i].ProductName, retailNames)
		if match == "" || score < 0.4 {
			continue
		}
		retailPrice := bestRetailPrice[match]
		if retailPrice > 0 && ranked[i].AvgPriceNZD > 0 {
			ranked[i].RetailGapPct = math.Round(
				(ranked[i].AvgPriceNZD-retailPrice)/retailPrice*100*100) / 100
		}
	}
}

func newRankCmd(flags *rootFlags) *cobra.Command {
	var top int

	cmd := &cobra.Command{
		Use:   "rank",
		Short: "Show ranked Pokemon boxes by combined score across all sources",
		Example: strings.TrimSpace(`
  pokemon-tracker rank
  pokemon-tracker rank --top 10 --json`),
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			listings, err := db.GetLatestListings(cmd.Context())
			if err != nil {
				return fmt.Errorf("loading listings: %w", err)
			}
			if len(listings) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No data — run `pokemon-tracker sync` first")
				return nil
			}

			ranked := computeRanking(listings)

			// Enrich retail gap using NZ JB Hi-Fi / Warehouse prices
			retailStock, _ := db.GetAllLatestRetailStock(cmd.Context())
			enrichNZRetailGap(ranked, retailStock)

			if top > 0 && top < len(ranked) {
				ranked = ranked[:top]
			}

			if flags.asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(ranked)
			}

			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 2, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "RANK\tNAME\tSOURCES\tPRICE NZD\tSCORE\tVELOCITY\tSELLERS\tRETAIL GAP%")
			for _, r := range ranked {
				fmt.Fprintf(tw, "%d\t%s\t%s\t$%.2f\t%.3f\t%.1f%%\t%d\t%.1f%%\n",
					r.Rank, r.ProductName, r.Sources, r.AvgPriceNZD, r.Score, r.Velocity, r.SellerCount, r.RetailGapPct)
			}
			return tw.Flush()
		},
	}
	cmd.Flags().IntVar(&top, "top", 0, "Limit output to top N boxes (0 = all)")
	return cmd
}
