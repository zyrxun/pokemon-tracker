// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"pokemon-tracker/internal/store"
)

const cmBaseURL = "https://www.cardmerchant.co.nz"

var cmCollections = []string{
	"pokemon-sealed",
	"pokemon-booster-packs",
	"pokemon-collection-boxes",
}

type cmProductsResponse struct {
	Products []cmProduct `json:"products"`
}

type cmProduct struct {
	Title    string      `json:"title"`
	Handle   string      `json:"handle"`
	Variants []cmVariant `json:"variants"`
}

type cmVariant struct {
	Price     string `json:"price"`
	Available bool   `json:"available"`
}

var reLinkNext = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

func scrapeCardMerchantGo(ctx context.Context) ([]store.RetailStockRow, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	seen := map[string]bool{}
	var all []store.RetailStockRow

	for _, collection := range cmCollections {
		url := fmt.Sprintf("%s/collections/%s/products.json?limit=250", cmBaseURL, collection)
		for url != "" {
			req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("User-Agent", "Mozilla/5.0")

			resp, err := client.Do(req)
			if err != nil {
				return nil, fmt.Errorf("cardmerchant: %w", err)
			}

			var result cmProductsResponse
			if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
				resp.Body.Close()
				break
			}

			linkHeader := resp.Header.Get("Link")
			resp.Body.Close()
			url = ""
			if m := reLinkNext.FindStringSubmatch(linkHeader); m != nil {
				url = m[1]
			}

			for _, p := range result.Products {
				if seen[p.Handle] {
					continue
				}
				seen[p.Handle] = true

				var price float64
				var inStock bool
				for _, v := range p.Variants {
					if f, err := strconv.ParseFloat(v.Price, 64); err == nil && f > price {
						price = f
					}
					if v.Available {
						inStock = true
					}
				}
				if price == 0 {
					continue
				}

				all = append(all, store.RetailStockRow{
					ProductName: p.Title,
					Site:        "cardmerchant",
					URL:         cmBaseURL + "/products/" + p.Handle,
					PriceNZD:    price,
					InStock:     inStock,
					Location:    "Online",
				})
			}
		}
	}
	return all, nil
}
