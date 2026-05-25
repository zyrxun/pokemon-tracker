// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"pokemon-tracker/internal/store"
)

const (
	farmersCnstrcKey     = "key_wafe8wrKCXfPyWKw"
	farmersCnstrcBaseURL = "https://ac.cnstrc.com/search"
	farmersProductBase   = "https://www.farmers.co.nz"
)

type farmersSearchResponse struct {
	Response struct {
		TotalNumResults int             `json:"total_num_results"`
		Results         []farmersResult `json:"results"`
	} `json:"response"`
}

type farmersResult struct {
	Value string             `json:"value"`
	Data  farmersResultData  `json:"data"`
}

type farmersResultData struct {
	URL         string `json:"url"`
	StockStatus string `json:"stockstatus"`
}

func scrapeFarmersGo(ctx context.Context) ([]store.RetailStockRow, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	queries := []string{"pokemon booster", "pokemon elite trainer", "pokemon collection", "pokemon tin"}
	seen := map[string]bool{}
	var all []store.RetailStockRow

	for _, q := range queries {
		for page := 1; ; page++ {
			params := url.Values{}
			params.Set("key", farmersCnstrcKey)
			params.Set("num_results_per_page", "100")
			params.Set("page", fmt.Sprintf("%d", page))

			reqURL := fmt.Sprintf("%s/%s?%s", farmersCnstrcBaseURL, url.PathEscape(q), params.Encode())
			req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("User-Agent", "Mozilla/5.0")

			resp, err := client.Do(req)
			if err != nil {
				return nil, fmt.Errorf("farmers cnstrc: %w", err)
			}
			var result farmersSearchResponse
			if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
				resp.Body.Close()
				break
			}
			resp.Body.Close()

			for _, r := range result.Response.Results {
				if !isPokemonSealedGo(r.Value) {
					continue
				}
				productURL := r.Data.URL
				if productURL == "" {
					continue
				}
				if seen[productURL] {
					continue
				}
				seen[productURL] = true

				inStock := strings.EqualFold(r.Data.StockStatus, "in stock")

				all = append(all, store.RetailStockRow{
					ProductName: r.Value,
					Site:        "farmers",
					URL:         farmersProductBase + "/" + productURL,
					PriceNZD:    0,
					InStock:     inStock,
					Location:    "In-store",
				})
			}

			if page*100 >= result.Response.TotalNumResults || len(result.Response.Results) == 0 {
				break
			}
		}
	}
	return all, nil
}
