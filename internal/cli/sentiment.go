// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"pokemon-tracker/internal/store"

	"github.com/spf13/cobra"
)


const (
	redditSearchURL    = "https://www.reddit.com/r/PokemonTCG/search.json"
	claudeAPIURL       = "https://api.anthropic.com/v1/messages"
	claudeModel        = "claude-haiku-4-5-20251001"
	sentimentSpendCap  = 2.0  // USD per month hard cap
	// Haiku pricing: $0.80/M input tokens, $4.00/M output tokens
	// ~500 tokens input per product → ~$0.0004 per product → 5000 products per dollar
	costPerProduct     = 0.001 // conservative estimate USD
)

// redditPost is one Reddit submission, including its creation epoch for temporal auditing.
type redditPost struct {
	Title      string
	Selftext   string
	CreatedUTC int64
}

type redditListing struct {
	Data struct {
		Children []struct {
			Data struct {
				Title      string  `json:"title"`
				Selftext   string  `json:"selftext"`
				Score      int     `json:"score"`
				CreatedUTC float64 `json:"created_utc"`
			} `json:"data"`
		} `json:"children"`
	} `json:"data"`
}

type claudeRequest struct {
	Model     string          `json:"model"`
	MaxTokens int             `json:"max_tokens"`
	Messages  []claudeMessage `json:"messages"`
}

type claudeMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type claudeResponse struct {
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`
}

type sentimentResult struct {
	Score float64 `json:"score"`
}

func newSentimentSyncCmd(flags *rootFlags) *cobra.Command {
	var dryRun bool
	var spendCapUSD float64

	cmd := &cobra.Command{
		Use:   "sentiment-sync",
		Short: "Score Reddit hype for ranked Pokemon boxes using Claude AI",
		RunE: func(cmd *cobra.Command, args []string) error {
			apiKey := os.Getenv("ANTHROPIC_API_KEY")
			if apiKey == "" {
				return fmt.Errorf("ANTHROPIC_API_KEY not set — add it to ~/.config/pokemon-tracker/env")
			}

			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			ctx := cmd.Context()

			// Check current month spend against cap
			spent, err := db.GetAPISpend(ctx, "anthropic")
			if err != nil {
				return fmt.Errorf("checking spend: %w", err)
			}
			if spent >= spendCapUSD {
				logf(flags, "anthropic spend cap reached: $%.4f / $%.2f this month — skipping sentiment-sync", spent, spendCapUSD)
				return nil
			}
			remaining := spendCapUSD - spent
			logf(flags, "anthropic spend this month: $%.4f / $%.2f (remaining: $%.4f)", spent, spendCapUSD, remaining)

			// Get ranked product names
			listings, err := db.GetLatestListings(ctx)
			if err != nil {
				return fmt.Errorf("loading listings: %w", err)
			}
			// Deduplicate product names, preserve order
			seen := map[string]bool{}
			var products []string
			for _, l := range listings {
				if !seen[l.ProductName] {
					seen[l.ProductName] = true
					products = append(products, l.ProductName)
				}
			}

			client := &http.Client{Timeout: 20 * time.Second}
			var synced int

			for _, product := range products {
				// Check spend cap before each product
				spent, _ = db.GetAPISpend(ctx, "anthropic")
				if spent >= spendCapUSD {
					logf(flags, "spend cap hit mid-run ($%.4f) — stopping early", spent)
					break
				}

				// Skip if scored within last 24h
			age, _ := db.GetSentimentAge(ctx, product)
			if age < 24 {
				logf(flags, "  %s: skipping (scored %.0fh ago)", truncate(product, 40), age)
				continue
			}

			posts, err := fetchRedditPosts(ctx, client, product, 0)
				if err != nil {
					logf(flags, "reddit fetch failed for %q: %v", product, err)
					continue
				}
				if len(posts) == 0 {
					logf(flags, "  %s: no Reddit posts found", truncate(product, 40))
					continue
				}

				if dryRun {
					logf(flags, "  [dry-run] %s: %d posts found", truncate(product, 40), len(posts))
					continue
				}

				priceHist, _ := db.PriceHistory(ctx, product, 30)
				sentHist, _ := db.GetSentimentHistory(ctx, product, 30)

				score, err := scoreWithClaude(ctx, client, apiKey, product, posts, priceHist, sentHist)
				if err != nil {
					logf(flags, "  claude error for %q: %v", product, err)
					continue
				}

				// Record estimated spend
				if _, err := db.AddAPISpend(ctx, "anthropic", costPerProduct); err != nil {
					logf(flags, "warning: spend tracking failed: %v", err)
				}

				if err := db.UpsertSentiment(ctx, product, score, len(posts)); err != nil {
					logf(flags, "  db error for %q: %v", product, err)
					continue
				}

				label := sentimentLabel(score)
				logf(flags, "  %s: %.2f (%s) — %d posts", truncate(product, 40), score, label, len(posts))
				synced++

				// Haiku free tier: 5 req/min → wait 13s between calls
				time.Sleep(13 * time.Second)
			}

			if !dryRun {
				finalSpend, _ := db.GetAPISpend(ctx, "anthropic")
				logf(flags, "sentiment-sync complete: %d products scored | month spend: $%.4f / $%.2f", synced, finalSpend, spendCapUSD)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Fetch Reddit posts but skip Claude API calls")
	cmd.Flags().Float64Var(&spendCapUSD, "spend-cap", sentimentSpendCap, "Monthly Claude API spend cap in USD")
	return cmd
}

// fetchRedditPosts fetches recent r/PokemonTCG posts for a product.
// beforeEpoch=0 means real-time (no before= filter). Non-zero adds before=<epoch>
// to the Reddit query — required to prevent look-ahead bias in any backfill mode.
func fetchRedditPosts(ctx context.Context, client *http.Client, productName string, beforeEpoch int64) ([]redditPost, error) {
	q := productName
	for _, prefix := range []string{"Pokemon Trading Card Game: ", "Pokemon Trading Card Game ", "Pokemon TCG: ", "Pokemon TCG "} {
		q = strings.TrimPrefix(q, prefix)
	}
	words := strings.Fields(q)
	if len(words) > 4 {
		words = words[:4]
	}
	q = strings.Join(words, " ")

	params := url.Values{}
	params.Set("q", q)
	params.Set("sort", "new")
	params.Set("limit", "15")
	params.Set("t", "month")
	params.Set("restrict_sr", "1")
	if beforeEpoch > 0 {
		params.Set("before", fmt.Sprintf("%d", beforeEpoch))
	}

	reqURL := redditSearchURL + "?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "pokemon-tracker/1.0 (NZ market research bot)")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var listing redditListing
	if err := json.NewDecoder(resp.Body).Decode(&listing); err != nil {
		return nil, err
	}

	var posts []redditPost
	for _, child := range listing.Data.Children {
		d := child.Data
		p := redditPost{
			Title:      d.Title,
			CreatedUTC: int64(d.CreatedUTC),
		}
		if d.Selftext != "" && d.Selftext != "[removed]" && d.Selftext != "[deleted]" {
			body := d.Selftext
			if len(body) > 400 {
				body = body[:400]
			}
			p.Selftext = body
		}
		posts = append(posts, p)
	}
	return posts, nil
}

func buildPriceTable(history []store.PricePoint) string {
	if len(history) == 0 {
		return ""
	}
	type dayAgg struct{ sum float64; count int }
	order := []string{}
	byDay := map[string]*dayAgg{}
	for _, p := range history {
		day := p.SnappedAt
		if len(day) > 10 {
			day = day[:10]
		}
		if _, ok := byDay[day]; !ok {
			order = append(order, day)
			byDay[day] = &dayAgg{}
		}
		byDay[day].sum += p.PriceNZD
		byDay[day].count++
	}
	var sb strings.Builder
	sb.WriteString("date       | avg_nzd | vel%\n")
	var prevAvg float64
	for i, day := range order {
		a := byDay[day]
		avg := a.sum / float64(a.count)
		velStr := "—"
		if i > 0 && prevAvg > 0 {
			vel := (avg - prevAvg) / prevAvg * 100
			velStr = fmt.Sprintf("%+.1f%%", vel)
		}
		sb.WriteString(fmt.Sprintf("%s | %7.2f | %s\n", day, avg, velStr))
		prevAvg = avg
	}
	return sb.String()
}

func buildSentimentHistory(history []store.SentimentPoint) string {
	if len(history) == 0 {
		return ""
	}
	if len(history) > 5 {
		history = history[len(history)-5:]
	}
	var sb strings.Builder
	sb.WriteString("date       | score\n")
	for _, p := range history {
		day := p.ComputedAt
		if len(day) > 10 {
			day = day[:10]
		}
		sb.WriteString(fmt.Sprintf("%s | %+.2f\n", day, p.Score))
	}
	return sb.String()
}

func scoreWithClaude(ctx context.Context, client *http.Client, apiKey, productName string, posts []redditPost, priceHistory []store.PricePoint, sentHistory []store.SentimentPoint) (float64, error) {
	var postTexts []string
	for _, p := range posts {
		text := p.Title
		if p.Selftext != "" {
			text += "\n" + p.Selftext
		}
		postTexts = append(postTexts, text)
	}
	postsText := strings.Join(postTexts, "\n---\n")
	if len(postsText) > 4000 {
		postsText = postsText[:4000]
	}

	var promptSB strings.Builder
	fmt.Fprintf(&promptSB, "You are analyzing Pokemon TCG community sentiment for the product: %q\n\n", productName)
	promptSB.WriteString("Here are recent Reddit posts from r/PokemonTCG about this product:\n\n")
	promptSB.WriteString(postsText)

	if pt := buildPriceTable(priceHistory); pt != "" {
		promptSB.WriteString("\n\nPrice trajectory (last 30 days):\n")
		promptSB.WriteString(pt)
	}
	if sh := buildSentimentHistory(sentHistory); sh != "" {
		promptSB.WriteString("\nPrevious sentiment scores (most recent last):\n")
		promptSB.WriteString(sh)
		promptSB.WriteString("\nUse the trajectory data to reason about momentum. If sentiment was low but is now climbing AND price has not yet responded, treat that as an early signal worth a higher score. If price has already spiked to match sentiment, be more conservative.\n")
	}

	promptSB.WriteString(`
Score the overall community hype/sentiment for this Pokemon set on a scale from -1.0 to 1.0.
Use this scale STRICTLY — most products should score between -0.3 and 0.5:

- 1.0 = viral frenzy, selling out within minutes, mass FOMO, widespread media coverage
- 0.7 = genuinely hot, consistent sell-outs, strong pull-rate praise, high demand
- 0.5 = clearly positive buzz, people excited but product is available
- 0.3 = mild positivity, some interest, nothing remarkable
- 0.0 = neutral or mixed opinions
- -0.3 = more negative than positive, complaints about pulls or price
- -0.7 = widespread disappointment, many people saying to avoid
- -1.0 = very negative, community consensus is dead set / avoid completely

Be conservative. A score above 0.65 should be rare — reserved for sets with genuine sell-out urgency.
Consider: sell-out reports, pull rates, price complaints, restock FOMO, general excitement level.
Respond with ONLY valid JSON: {"score": <number between -1.0 and 1.0>}`)

	prompt := promptSB.String()

	body, _ := json.Marshal(claudeRequest{
		Model:     claudeModel,
		MaxTokens: 50,
		Messages:  []claudeMessage{{Role: "user", Content: prompt}},
	})

	req, err := http.NewRequestWithContext(ctx, "POST", claudeAPIURL, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	var raw map[string]json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return 0, err
	}
	if errMsg, ok := raw["error"]; ok {
		return 0, fmt.Errorf("claude API error: %s", errMsg)
	}
	var claudeResp claudeResponse
	contentBytes, _ := raw["content"]
	if err := json.Unmarshal(contentBytes, &claudeResp.Content); err != nil || len(claudeResp.Content) == 0 {
		return 0, fmt.Errorf("empty claude response (status %d)", resp.StatusCode)
	}

	// Strip markdown code fences if present
	text := strings.TrimSpace(claudeResp.Content[0].Text)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	text = strings.TrimSpace(text)

	var result sentimentResult
	if err := json.Unmarshal([]byte(text), &result); err != nil {
		return 0, fmt.Errorf("parsing claude JSON %q: %w", text, err)
	}

	// Clamp to [-1, 1]
	if result.Score > 1.0 {
		result.Score = 1.0
	}
	if result.Score < -1.0 {
		result.Score = -1.0
	}
	return result.Score, nil
}

func sentimentLabel(score float64) string {
	switch {
	case score >= 0.65:
		return "HOT"
	case score >= 0.3:
		return "WARM"
	case score <= -0.3:
		return "COLD"
	default:
		return "neutral"
	}
}
