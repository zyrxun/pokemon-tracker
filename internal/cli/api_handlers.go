// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"pokemon-tracker/internal/store"

	"github.com/go-chi/chi/v5"
	"golang.org/x/time/rate"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// GET /api/v1/rankings
func handleRankings(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		listings, err := db.GetLatestListings(ctx)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "loading listings: "+err.Error())
			return
		}
		ranked := computeRanking(listings)
		retail, _ := db.GetAllLatestRetailStock(ctx)
		enrichNZRetailGap(ranked, retail)
		ebayCounts, _ := db.EbayListingCounts(ctx)
		for i := range ranked {
			ranked[i].EbayListings = ebayCounts[ranked[i].ProductName]
		}
		writeJSON(w, http.StatusOK, ranked)
	}
}

// GET /api/v1/retail
func handleRetail(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.GetAllLatestRetailStock(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// GET /api/v1/alerts
func handleAlerts(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.GetRecentAlerts(r.Context(), 50)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// GET /api/v1/drops
func handleDrops(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		since := time.Now().AddDate(0, 0, -7).Format(time.RFC3339)
		rows, err := db.GetRecentDrops(r.Context(), since)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// GET /api/v1/sentiment
func handleSentiment(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m, err := db.GetAllSentiment(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, m)
	}
}

// GET /api/v1/products/{name}/price-history
func handlePriceHistory(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := chi.URLParam(r, "name")
		days := 90
		if d := r.URL.Query().Get("days"); d != "" {
			if v, err := strconv.Atoi(d); err == nil && v > 0 {
				days = v
			}
		}
		points, err := db.PriceHistory(r.Context(), name, days)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, points)
	}
}

// GET /api/v1/products/{name}/sentiment
func handleProductSentiment(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := chi.URLParam(r, "name")
		days := 90
		if d := r.URL.Query().Get("days"); d != "" {
			if v, err := strconv.Atoi(d); err == nil && v > 0 {
				days = v
			}
		}
		points, err := db.GetSentimentHistory(r.Context(), name, days)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, points)
	}
}

// GET /api/v1/watchlist
func handleGetWatchlist(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.GetWatchlist(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// POST /api/v1/watchlist — body: {"product_id":"...","product_name":"...","price_alert_nzd":0}
func handleAddWatchlist(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ProductID    string  `json:"product_id"`
			ProductName  string  `json:"product_name"`
			PriceAlertNZD float64 `json:"price_alert_nzd"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		if body.ProductID == "" || body.ProductName == "" {
			writeError(w, http.StatusBadRequest, "product_id and product_name are required")
			return
		}
		row := store.WatchlistRow{
			ProductID:     body.ProductID,
			ProductName:   body.ProductName,
			PriceAlertNZD: body.PriceAlertNZD,
			Enabled:       true,
		}
		if err := db.UpsertWatchlistItem(r.Context(), row); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, row)
	}
}

// DELETE /api/v1/watchlist/{productId}
func handleDeleteWatchlist(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "productId")
		if err := db.DeleteWatchlistItem(r.Context(), id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// GET /api/v1/portfolio
func handleGetPortfolio(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cards, err := db.GetPortfolio(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, cards)
	}
}

// POST /api/v1/portfolio
func handleAddPortfolioCard(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var card store.PortfolioCard
		if err := json.NewDecoder(r.Body).Decode(&card); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		if card.CardID == "" || card.CardName == "" {
			writeError(w, http.StatusBadRequest, "card_id and card_name are required")
			return
		}
		if card.Quantity < 1 {
			card.Quantity = 1
		}
		if card.Condition == "" {
			card.Condition = "NM"
		}
		id, err := db.AddPortfolioCard(r.Context(), card)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		card.ID = id
		// snapshot after mutation
		go snapshotPortfolio(db)
		writeJSON(w, http.StatusCreated, card)
	}
}

// PUT /api/v1/portfolio/{id}
func handleUpdatePortfolioCard(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := chi.URLParam(r, "id")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid id")
			return
		}
		var body struct {
			Quantity  int    `json:"quantity"`
			Condition string `json:"condition"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		if body.Quantity < 1 {
			body.Quantity = 1
		}
		if err := db.UpdatePortfolioCard(r.Context(), id, body.Quantity, body.Condition); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		go snapshotPortfolio(db)
		w.WriteHeader(http.StatusNoContent)
	}
}

// DELETE /api/v1/portfolio/{id}
func handleDeletePortfolioCard(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := chi.URLParam(r, "id")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid id")
			return
		}
		if err := db.DeletePortfolioCard(r.Context(), id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		go snapshotPortfolio(db)
		w.WriteHeader(http.StatusNoContent)
	}
}

// GET /api/v1/portfolio/value
func handlePortfolioValue(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		val, count, err := db.PortfolioTotalValue(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		days := 30
		if d := r.URL.Query().Get("history_days"); d != "" {
			if v, err := strconv.Atoi(d); err == nil && v > 0 {
				days = v
			}
		}
		snapshots, _ := db.GetPortfolioSnapshots(r.Context(), days)
		writeJSON(w, http.StatusOK, map[string]any{
			"total_nzd":  val,
			"card_count": count,
			"history":    snapshots,
		})
	}
}

// POST /api/v1/cards/identify — multipart image
func handleCardIdentify(db *store.Store, limiter *rate.Limiter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !limiter.Allow() {
			writeError(w, http.StatusTooManyRequests, "rate limit: 1 request per 5 seconds")
			return
		}
		// Parse multipart
		if err := r.ParseMultipartForm(5 << 20); err != nil {
			writeError(w, http.StatusBadRequest, "image must be ≤ 5MB")
			return
		}
		file, header, err := r.FormFile("image")
		if err != nil {
			writeError(w, http.StatusBadRequest, "missing 'image' field in form")
			return
		}
		defer file.Close()
		_ = header

		// OCR via pokemontcg.io text search (gosseract deferred — needs Tesseract C lib)
		// For now: accept an optional card_name query param for manual lookup
		cardName := strings.TrimSpace(r.FormValue("card_name"))
		if cardName == "" {
			writeError(w, http.StatusNotImplemented,
				"OCR not yet available (gosseract pending Tesseract install). "+
					"Pass card_name form field for manual lookup.")
			return
		}

		result, err := fetchCardByName(r.Context(), cardName, "")
		if err != nil {
			writeError(w, http.StatusNotFound, fmt.Sprintf("card not found: %s", err.Error()))
			return
		}

		fxRate, _ := LiveUSDToNZD()
		if fxRate == 0 {
			fxRate = 1.65 // fallback
		}
		result.PriceNZD = result.PriceUSD * fxRate

		// Cache the price
		if result.CardID != "" && result.PriceNZD > 0 {
			_ = db.UpsertCardPrice(r.Context(), result.CardID, result.Source, result.PriceNZD)
		}

		writeJSON(w, http.StatusOK, result)
	}
}

// GET /api/v1/cards/{pokemontcgId}
func handleCardDetail(db *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cardID := chi.URLParam(r, "pokemontcgId")
		result, err := fetchCardByID(r.Context(), cardID)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		fxRate, _ := LiveUSDToNZD()
		if fxRate == 0 {
			fxRate = 1.65
		}
		result.PriceNZD = result.PriceUSD * fxRate

		// Update cached price
		if result.PriceNZD > 0 {
			_ = db.UpsertCardPrice(r.Context(), result.CardID, result.Source, result.PriceNZD)
		}

		writeJSON(w, http.StatusOK, result)
	}
}

func snapshotPortfolio(db *store.Store) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	val, count, err := db.PortfolioTotalValue(ctx)
	if err == nil && count > 0 {
		_ = db.InsertPortfolioSnapshot(ctx, val, count)
	}
}
