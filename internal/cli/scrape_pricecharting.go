// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"pokemon-tracker/internal/store"
)

const (
	pcAPIToken  = "c0b53bce27c1bdab90b1605249e600dc43dfd1d5"
	pcBaseURL   = "https://www.pricecharting.com"
	pcUSDToNZD  = 1.65 // approximate; same rate used for tcgplayer
	// Rate limit: PriceCharting asks max 1 req/5min per URL; we hit different pages so 2s is fine
	pcSleepBetween = 2 * time.Second
)

type pcSearchResult struct {
	Products []pcProduct `json:"products"`
	Status   string      `json:"status"`
}

type pcProduct struct {
	ID          string `json:"id"`
	ProductName string `json:"product-name"`
	ConsoleName string `json:"console-name"`
}

var (
	reUngraded = regexp.MustCompile(`(?i)id="used-price[^"]*"[^>]*>\s*\$?([\d,]+\.?\d*)`)
	reVolume   = regexp.MustCompile(`(?i)volume:&nbsp;\s*([^<]+)`)
	rePCPrice  = regexp.MustCompile(`\$([\d,]+\.?\d+)`)
)

func scrapePriceChartingGo(ctx context.Context, products []string) ([]store.BoxListing, error) {
	client := &http.Client{Timeout: 20 * time.Second}
	var out []store.BoxListing
	seen := map[string]bool{}

	for _, name := range products {
		if seen[name] {
			continue
		}
		seen[name] = true

		// Step 1: search API for product ID
		pcProd, err := pcSearch(ctx, client, name)
		if err != nil || pcProd == nil {
			continue
		}

		time.Sleep(pcSleepBetween)

		// Step 2: scrape product page for ungraded price + volume
		priceUSD, volume, pageURL, err := pcScrapeProduct(ctx, client, pcProd)
		if err != nil || priceUSD <= 0 {
			continue
		}

		priceNZD := priceUSD * pcUSDToNZD

		// Map volume string to a seller_count proxy
		sellerCount := pcVolumeToCount(volume)

		productID := fmt.Sprintf("pricecharting:%s", pcProd.ID)
		out = append(out, store.BoxListing{
			ProductID:   productID,
			ProductName: name,
			Source:      "pricecharting",
			PriceNZD:    priceNZD,
			SellerCount: sellerCount,
			SnappedAt:   time.Now().UTC().Format(time.RFC3339),
		})
		_ = pageURL
	}
	return out, nil
}

func pcSearch(ctx context.Context, client *http.Client, productName string) (*pcProduct, error) {
	// Strip common prefixes to get a tighter query
	q := productName
	for _, pfx := range []string{"Pokemon Trading Card Game: ", "Pokemon TCG: ", "Pokemon Trading Card Game ", "Pokemon TCG "} {
		q = strings.TrimPrefix(q, pfx)
	}
	// Take first 5 words
	words := strings.Fields(q)
	if len(words) > 5 {
		words = words[:5]
	}
	q = strings.Join(words, " ")

	searchURL := fmt.Sprintf("%s/api/products?t=%s&q=%s", pcBaseURL, pcAPIToken, url.QueryEscape(q))
	req, err := http.NewRequestWithContext(ctx, "GET", searchURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "pokemon-tracker/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result pcSearchResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	// Find best match: prefer console name containing "Pokemon" and product name similarity
	for _, p := range result.Products {
		if !strings.Contains(strings.ToLower(p.ConsoleName), "pokemon") {
			continue
		}
		return &p, nil
	}
	return nil, nil
}

func pcScrapeProduct(ctx context.Context, client *http.Client, p *pcProduct) (priceUSD float64, volume string, pageURL string, err error) {
	// Build the product page URL from the API product ID
	pageURL = fmt.Sprintf("%s/api/product?t=%s&id=%s", pcBaseURL, pcAPIToken, p.ID)
	// The API product endpoint doesn't return prices — use the HTML page instead.
	// URL pattern: /game/<console-slug>/<product-slug>
	consoleSlug := slugify(p.ConsoleName)
	productSlug := slugify(p.ProductName)
	pageURL = fmt.Sprintf("%s/game/%s/%s", pcBaseURL, consoleSlug, productSlug)

	req, err := http.NewRequestWithContext(ctx, "GET", pageURL, nil)
	if err != nil {
		return 0, "", pageURL, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36")

	resp, err := client.Do(req)
	if err != nil {
		return 0, "", pageURL, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == 404 {
		return 0, "", pageURL, fmt.Errorf("404: %s", pageURL)
	}

	// Read body (limit to 200KB — price table is near the top)
	buf := make([]byte, 200*1024)
	n, _ := resp.Body.Read(buf)
	body := string(buf[:n])

	// Extract ungraded (sealed) price — first dollar amount in the price table
	// PriceCharting shows: Ungraded | Grade 7 | ... — ungraded is the sealed market price
	priceUSD = pcExtractPrice(body)
	volume = pcExtractVolume(body)
	return priceUSD, volume, pageURL, nil
}

func pcExtractPrice(body string) float64 {
	// Find the prices table — look for the first $XX.XX after "Ungraded"
	idx := strings.Index(body, "Ungraded")
	if idx < 0 {
		return 0
	}
	section := body[idx:]
	if len(section) > 2000 {
		section = section[:2000]
	}
	m := rePCPrice.FindStringSubmatch(section)
	if m == nil {
		return 0
	}
	s := strings.ReplaceAll(m[1], ",", "")
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

func pcExtractVolume(body string) string {
	m := reVolume.FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

func pcVolumeToCount(volume string) int {
	volume = strings.ToLower(volume)
	switch {
	case strings.Contains(volume, "rare"):
		return 1
	case strings.Contains(volume, "per day"):
		// "N sale per day" or "N sales per day"
		var n int
		fmt.Sscanf(volume, "%d", &n)
		if n <= 0 {
			n = 1
		}
		return n * 30 // approximate monthly volume
	case strings.Contains(volume, "per week"):
		var n int
		fmt.Sscanf(volume, "%d", &n)
		if n <= 0 {
			n = 1
		}
		return n * 4
	case strings.Contains(volume, "per month"):
		var n int
		fmt.Sscanf(volume, "%d", &n)
		if n <= 0 {
			n = 1
		}
		return n
	default:
		return 2
	}
}

func slugify(s string) string {
	s = strings.ToLower(s)
	s = regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	return s
}

type priceHistPoint struct {
	SnappedAt time.Time
	PriceUSD  float64
}

var reChartData = regexp.MustCompile(`(?s)VGPC\.chart_data\s*=\s*(\{.*?\});`)

// pcFetchPriceHistory fetches historical price data from the product page's embedded
// VGPC.chart_data JSON. Uses the "used" series which contains the ungraded market price.
// Returns monthly data points (PriceCharting updates ~monthly).
func pcFetchPriceHistory(ctx context.Context, client *http.Client, p *pcProduct) ([]priceHistPoint, error) {
	consoleSlug := slugify(p.ConsoleName)
	productSlug := slugify(p.ProductName)
	pageURL := fmt.Sprintf("%s/game/%s/%s", pcBaseURL, consoleSlug, productSlug)

	req, err := http.NewRequestWithContext(ctx, "GET", pageURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, pageURL)
	}

	// Read enough to capture VGPC.chart_data (appears in first ~50KB of the page)
	buf := make([]byte, 512*1024)
	n, _ := resp.Body.Read(buf)
	body := string(buf[:n])

	m := reChartData.FindStringSubmatch(body)
	if m == nil {
		return nil, nil // no chart data on this page
	}

	var chartData map[string][][2]float64
	if err := json.Unmarshal([]byte(m[1]), &chartData); err != nil {
		return nil, fmt.Errorf("parsing chart_data: %w", err)
	}

	// "used" series = ungraded/sealed market price (prices are in cents)
	series := chartData["used"]
	if len(series) == 0 {
		return nil, nil
	}

	var out []priceHistPoint
	for _, pt := range series {
		if pt[1] <= 0 {
			continue
		}
		out = append(out, priceHistPoint{
			SnappedAt: time.Unix(int64(pt[0])/1000, 0).UTC(),
			PriceUSD:  pt[1] / 100.0,
		})
	}
	return out, nil
}
