// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"pokemon-tracker/internal/store"
)

const (
	jbAlgoliaAppID  = "VHBKEAHERO"
	jbAlgoliaAPIKey = "74be29bb477b82649e40a534e494d26d"
	jbAlgoliaIndex  = "shopify_products_families"
	jbBaseURL       = "https://www.jbhifi.co.nz/products/"
)

type jbAlgoliaRequest struct {
	Query       string `json:"query"`
	HitsPerPage int    `json:"hitsPerPage"`
	Page        int    `json:"page"`
}

type jbAlgoliaResponse struct {
	Hits         []jbHit `json:"hits"`
	NbHits       int     `json:"nbHits"`
	NbPages      int     `json:"nbPages"`
}

type jbHit struct {
	Title        string         `json:"title"`
	Handle       string         `json:"handle"`
	Price        float64        `json:"price"`
	Availability jbAvailability `json:"availability"`
}

type jbAvailability struct {
	OverallStatus        string `json:"overallStatus"`
	CanBuyOnline         bool   `json:"canBuyOnline"`
	ClickNCollectStatus  string `json:"clickNCollectStatus"`
	CashNCarryStatus     string `json:"cashNCarryStatus"`
}

func scrapeJBHiFiGo(ctx context.Context) ([]store.RetailStockRow, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	url := fmt.Sprintf("https://%s-dsn.algolia.net/1/indexes/%s/query", jbAlgoliaAppID, jbAlgoliaIndex)

	var all []store.RetailStockRow
	queries := []string{
		"pokemon booster box", "pokemon elite trainer box", "pokemon collection box",
		"pokemon tin", "pokemon booster bundle", "pokemon special collection",
		"pokemon ultra premium collection", "pokemon trainer box", "pokemon blister",
		"pokemon premium collection", "pokemon gift box",
	}

	seen := map[string]bool{}
	for _, q := range queries {
		for page := 0; ; page++ {
			body, _ := json.Marshal(jbAlgoliaRequest{Query: q, HitsPerPage: 50, Page: page})
			req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
			if err != nil {
				return nil, err
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("x-algolia-api-key", jbAlgoliaAPIKey)
			req.Header.Set("x-algolia-application-id", jbAlgoliaAppID)

			resp, err := client.Do(req)
			if err != nil {
				return nil, fmt.Errorf("jbhifi algolia: %w", err)
			}
			var result jbAlgoliaResponse
			if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
				resp.Body.Close()
				break
			}
			resp.Body.Close()

			for _, h := range result.Hits {
				if !isPokemonSealedGo(h.Title) {
					continue
				}
				if seen[h.Handle] {
					continue
				}
				seen[h.Handle] = true
				inStock := h.Availability.OverallStatus == "InStock" || h.Availability.OverallStatus == "LimitedStock"
				var locParts []string
				if h.Availability.CanBuyOnline {
					locParts = append(locParts, "Online")
				}
				switch h.Availability.CashNCarryStatus {
				case "InStock":
					locParts = append(locParts, "In-store (multiple locations)")
				case "LimitedStock":
					locParts = append(locParts, "In-store (limited — check website)")
				}
				switch h.Availability.ClickNCollectStatus {
				case "InStock":
					locParts = append(locParts, "Click & Collect")
				case "LimitedStock":
					locParts = append(locParts, "Click & Collect (limited)")
				}
				location := strings.Join(locParts, " · ")
				if location == "" {
					location = "Check website"
				}
				all = append(all, store.RetailStockRow{
					ProductName: h.Title,
					Site:        "jbhifi",
					URL:         jbBaseURL + h.Handle,
					PriceNZD:    h.Price,
					InStock:     inStock,
					Location:    location,
				})
			}

			if page >= result.NbPages-1 {
				break
			}
		}
	}
	return all, nil
}

func isPokemonSealedGo(title string) bool {
	t := strings.ToLower(title)
	if !strings.Contains(t, "pokemon") && !strings.Contains(t, "pokémon") {
		return false
	}
	keywords := []string{"booster box", "booster bundle", "elite trainer", "etb", "collection box",
		"blister", " tin", "premium collection", "ultra premium", "build and battle", "gift box", "trainer box"}
	for _, k := range keywords {
		if strings.Contains(t, k) {
			return true
		}
	}
	return false
}
