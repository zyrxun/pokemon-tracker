// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"pokemon-tracker/internal/store"
)

const (
	kmartCnstrcKey     = "key_EyiTrcbGw7IFH3wR"
	kmartCnstrcBaseURL = "https://ac.cnstrc.com/search"
	kmartProductBase   = "https://www.kmart.co.nz"
)

type kmartSearchResponse struct {
	Response struct {
		TotalNumResults int          `json:"total_num_results"`
		Results         []kmartResult `json:"results"`
	} `json:"response"`
}

type kmartResult struct {
	Value string          `json:"value"`
	Data  kmartResultData `json:"data"`
}

type kmartResultData struct {
	URL      string                 `json:"url"`
	Price    float64                `json:"price"`
	StateOOS map[string]interface{} `json:"stateOOS"`
}

func scrapeKmartGo(ctx context.Context) ([]store.RetailStockRow, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	queries := []string{"pokemon booster", "pokemon elite trainer", "pokemon collection", "pokemon tin"}
	seen := map[string]bool{}
	var all []store.RetailStockRow

	for _, q := range queries {
		for page := 1; ; page++ {
			params := url.Values{}
			params.Set("key", kmartCnstrcKey)
			params.Set("num_results_per_page", "100")
			params.Set("page", fmt.Sprintf("%d", page))

			reqURL := fmt.Sprintf("%s/%s?%s", kmartCnstrcBaseURL, url.PathEscape(q), params.Encode())
			req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("User-Agent", "Mozilla/5.0")

			resp, err := client.Do(req)
			if err != nil {
				return nil, fmt.Errorf("kmart cnstrc: %w", err)
			}
			var result kmartSearchResponse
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

				// stateOOS == nil means out of stock; any value means stock exists
				inStock := r.Data.StateOOS != nil

				var location string
				if inStock {
					_, hasSI := r.Data.StateOOS["SI"]
					_, hasNI := r.Data.StateOOS["NI"]
					if hasSI && hasNI {
						location = "In-store · Online"
					} else if hasSI {
						location = "In-store"
					} else if hasNI {
						location = "Online"
					} else {
						location = "Check website"
					}
				}

				all = append(all, store.RetailStockRow{
					ProductName: r.Value,
					Site:        "kmart",
					URL:         kmartProductBase + productURL,
					PriceNZD:    r.Data.Price,
					InStock:     inStock,
					Location:    location,
				})
			}

			// Stop if we've seen all results
			total := result.Response.TotalNumResults
			if page*100 >= total || len(result.Response.Results) == 0 {
				break
			}
		}
	}
	return all, nil
}
