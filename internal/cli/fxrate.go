// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

var fxCache struct {
	mu        sync.Mutex
	rate      float64
	fetchedAt time.Time
}

// LiveUSDToNZD returns a USD→NZD rate fetched from open.er-api.com, cached for 1 hour.
func LiveUSDToNZD() (float64, error) {
	fxCache.mu.Lock()
	defer fxCache.mu.Unlock()
	if fxCache.rate > 0 && time.Since(fxCache.fetchedAt) < time.Hour {
		return fxCache.rate, nil
	}
	resp, err := http.Get("https://open.er-api.com/v6/latest/USD")
	if err != nil {
		if fxCache.rate > 0 {
			return fxCache.rate, nil // serve stale if network down
		}
		return 0, fmt.Errorf("fetching FX rate: %w", err)
	}
	defer resp.Body.Close()
	var body struct {
		Rates map[string]float64 `json:"rates"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0, fmt.Errorf("decoding FX response: %w", err)
	}
	rate, ok := body.Rates["NZD"]
	if !ok || rate == 0 {
		return 0, fmt.Errorf("NZD rate missing from open.er-api.com response")
	}
	fxCache.rate = rate
	fxCache.fetchedAt = time.Now()
	return rate, nil
}
