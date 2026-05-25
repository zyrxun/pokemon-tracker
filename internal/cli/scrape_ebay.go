// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"pokemon-tracker/internal/store"
)

const (
	ebayTokenURL  = "https://api.ebay.com/identity/v1/oauth2/token"
	ebayBrowseURL = "https://api.ebay.com/buy/browse/v1/item_summary/search"
	ebayScope     = "https://api.ebay.com/oauth/api_scope"
	// EBAY_AU covers NZ sellers who list on eBay Australia.
	ebayMarketplace = "EBAY_AU"
)

// ebayTokenCache holds the current OAuth application token in memory.
var ebayTokenCache struct {
	mu        sync.Mutex
	value     string
	expiresAt time.Time
}

// ebayGetToken fetches (or returns cached) an application-level OAuth token
// using the Client Credentials grant. clientID is the eBay App ID (Client ID)
// and clientSecret is the Cert ID (Client Secret).
func ebayGetToken(ctx context.Context, client *http.Client, clientID, clientSecret string) (string, error) {
	ebayTokenCache.mu.Lock()
	defer ebayTokenCache.mu.Unlock()

	if ebayTokenCache.value != "" && time.Now().Before(ebayTokenCache.expiresAt) {
		return ebayTokenCache.value, nil
	}

	creds := base64.StdEncoding.EncodeToString([]byte(clientID + ":" + clientSecret))
	body := url.Values{}
	body.Set("grant_type", "client_credentials")
	body.Set("scope", ebayScope)

	req, err := http.NewRequestWithContext(ctx, "POST", ebayTokenURL, strings.NewReader(body.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Basic "+creds)

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("ebay token request: %w", err)
	}
	defer resp.Body.Close()

	var tok struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error"`
		ErrorDesc   string `json:"error_description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil {
		return "", fmt.Errorf("ebay token decode: %w", err)
	}
	if tok.Error != "" {
		return "", fmt.Errorf("ebay oauth: %s — %s", tok.Error, tok.ErrorDesc)
	}
	if tok.AccessToken == "" {
		return "", fmt.Errorf("ebay oauth: empty access_token (status %d)", resp.StatusCode)
	}

	ttl := time.Duration(tok.ExpiresIn)*time.Second - 60*time.Second // 60s safety margin
	ebayTokenCache.value = tok.AccessToken
	ebayTokenCache.expiresAt = time.Now().Add(ttl)
	return tok.AccessToken, nil
}

type ebayItemSummary struct {
	ItemID  string `json:"itemId"`
	Title   string `json:"title"`
	Price   struct {
		Value    string `json:"value"`
		Currency string `json:"currency"`
	} `json:"price"`
	ItemWebURL     string `json:"itemWebUrl"`
	BuyingOptions  []string `json:"buyingOptions"`
	Condition      string `json:"condition"`
}

type ebaySearchResponse struct {
	ItemSummaries []ebayItemSummary `json:"itemSummaries"`
	Total         int               `json:"total"`
	Next          string            `json:"next"`
	Warnings      []struct {
		Message string `json:"message"`
	} `json:"warnings"`
	Errors []struct {
		Message    string `json:"message"`
		LongMessage string `json:"longMessage"`
	} `json:"errors"`
}

// ebayBrowseListings queries the eBay Browse API for active listings matching
// query, converts prices to NZD, and matches titles against productNames.
// Results have source="ebay" (active ask prices, not sold prices).
func ebayBrowseListings(ctx context.Context, client *http.Client, clientID, clientSecret, query string, productNames []string) ([]store.BoxListing, error) {
	token, err := ebayGetToken(ctx, client, clientID, clientSecret)
	if err != nil {
		return nil, err
	}

	var out []store.BoxListing
	const pageSize = 200
	offset := 0

	for page := 0; page < 5; page++ {
		params := url.Values{}
		params.Set("q", query)
		params.Set("filter", "buyingOptions:{FIXED_PRICE}")
		params.Set("limit", fmt.Sprintf("%d", pageSize))
		params.Set("offset", fmt.Sprintf("%d", offset))

		req, err := http.NewRequestWithContext(ctx, "GET", ebayBrowseURL+"?"+params.Encode(), nil)
		if err != nil {
			return out, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-EBAY-C-MARKETPLACE-ID", ebayMarketplace)
		req.Header.Set("Content-Type", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			return out, fmt.Errorf("ebay browse: %w", err)
		}
		var result ebaySearchResponse
		_ = json.NewDecoder(resp.Body).Decode(&result)
		resp.Body.Close()

		if len(result.Errors) > 0 {
			return out, fmt.Errorf("ebay browse error: %s", result.Errors[0].LongMessage)
		}
		if len(result.ItemSummaries) == 0 {
			break
		}

		for _, item := range result.ItemSummaries {
			if !isPokemonSealedGo(item.Title) {
				continue
			}
			if item.Price.Value == "" {
				continue
			}
			var price float64
			fmt.Sscanf(item.Price.Value, "%f", &price)
			if price <= 0 {
				continue
			}
			currency := strings.ToUpper(item.Price.Currency)
			priceNZD := toNZD(price, currency)

			match, score := bestMatch(item.Title, productNames)
			if match == "" || score < 0.35 {
				continue
			}

			out = append(out, store.BoxListing{
				ProductID:   "ebay:" + item.ItemID,
				ProductName: match,
				Source:      "ebay",
				PriceNZD:    math.Round(priceNZD*100) / 100,
				SnappedAt:   time.Now().UTC().Format(time.RFC3339),
			})
		}

		offset += len(result.ItemSummaries)
		if offset >= result.Total || len(result.ItemSummaries) < pageSize {
			break
		}
	}
	return out, nil
}

// toNZD converts a price in the given currency to NZD using fixed approximate rates.
func toNZD(price float64, currency string) float64 {
	switch currency {
	case "NZD":
		return price
	case "USD":
		return price * pcUSDToNZD
	case "AUD":
		return price * 0.91
	case "GBP":
		return price * 2.12
	case "EUR":
		return price * 1.82
	case "CAD":
		return price * 1.22
	default:
		return price * pcUSDToNZD
	}
}
