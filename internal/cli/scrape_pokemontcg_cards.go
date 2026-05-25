// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// CardResult is the response for card identify / card detail endpoints.
type CardResult struct {
	CardID    string  `json:"card_id"`
	Name      string  `json:"name"`
	SetName   string  `json:"set_name"`
	SetNumber string  `json:"set_number"`
	ImageURL  string  `json:"image_url"`
	PriceUSD  float64 `json:"price_usd"`
	PriceNZD  float64 `json:"price_nzd"`
	Source    string  `json:"source"` // "tcgplayer" or "cardmarket"
}

type tcgCard struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Number string `json:"number"`
	Set    struct {
		Name string `json:"name"`
	} `json:"set"`
	Images struct {
		Large string `json:"large"`
		Small string `json:"small"`
	} `json:"images"`
	TCGPlayer *struct {
		Prices *struct {
			Holofoil *struct {
				Market float64 `json:"market"`
			} `json:"holofoil"`
			Normal *struct {
				Market float64 `json:"market"`
			} `json:"normal"`
			ReverseHolofoil *struct {
				Market float64 `json:"market"`
			} `json:"reverseHolofoil"`
		} `json:"prices"`
	} `json:"tcgplayer"`
	Cardmarket *struct {
		Prices *struct {
			AverageSellPrice float64 `json:"averageSellPrice"`
		} `json:"prices"`
	} `json:"cardmarket"`
}

type tcgCardSearchResponse struct {
	Data       []tcgCard `json:"data"`
	TotalCount int       `json:"totalCount"`
}

type tcgCardGetResponse struct {
	Data tcgCard `json:"data"`
}

var tcgHTTPClient = &http.Client{Timeout: 15 * time.Second}

func fetchCardByID(ctx context.Context, cardID string) (*CardResult, error) {
	req, err := http.NewRequestWithContext(ctx, "GET",
		tcgIOBaseURL+"/cards/"+url.PathEscape(cardID), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "pokemon-tracker/1.0")

	resp, err := tcgHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("card %q not found", cardID)
	}

	var result tcgCardGetResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return cardToResult(result.Data), nil
}

func fetchCardByName(ctx context.Context, name, setNumber string) (*CardResult, error) {
	q := fmt.Sprintf(`name:"%s"`, name)
	if setNumber != "" {
		q += fmt.Sprintf(` number:%s`, setNumber)
	}
	apiURL := fmt.Sprintf("%s/cards?q=%s&pageSize=5&orderBy=-set.releaseDate",
		tcgIOBaseURL, url.QueryEscape(q))

	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "pokemon-tracker/1.0")

	resp, err := tcgHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result tcgCardSearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	if len(result.Data) == 0 {
		return nil, fmt.Errorf("no cards found for %q", name)
	}
	// Return the most recent set's version
	return cardToResult(result.Data[0]), nil
}

func cardToResult(c tcgCard) *CardResult {
	r := &CardResult{
		CardID:    c.ID,
		Name:      c.Name,
		SetName:   c.Set.Name,
		SetNumber: c.Number,
		ImageURL:  c.Images.Large,
	}
	if r.ImageURL == "" {
		r.ImageURL = c.Images.Small
	}

	// Prefer TCGPlayer holofoil → normal → reverse holo, then Cardmarket
	if c.TCGPlayer != nil && c.TCGPlayer.Prices != nil {
		p := c.TCGPlayer.Prices
		if p.Holofoil != nil && p.Holofoil.Market > 0 {
			r.PriceUSD = p.Holofoil.Market
			r.Source = "tcgplayer"
		} else if p.Normal != nil && p.Normal.Market > 0 {
			r.PriceUSD = p.Normal.Market
			r.Source = "tcgplayer"
		} else if p.ReverseHolofoil != nil && p.ReverseHolofoil.Market > 0 {
			r.PriceUSD = p.ReverseHolofoil.Market
			r.Source = "tcgplayer"
		}
	}
	if r.PriceUSD == 0 && c.Cardmarket != nil && c.Cardmarket.Prices != nil {
		if c.Cardmarket.Prices.AverageSellPrice > 0 {
			r.PriceUSD = c.Cardmarket.Prices.AverageSellPrice
			r.Source = "cardmarket"
		}
	}
	return r
}
