// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Store wraps the SQLite connection.
type Store struct {
	db *sql.DB
}

// BoxListing is the cross-source normalized record.
type BoxListing struct {
	ProductID    string  `json:"product_id"`
	ProductName  string  `json:"product_name"`
	Source       string  `json:"source"`
	PriceNZD     float64 `json:"price_nzd"`
	Velocity     float64 `json:"velocity"`
	SellerCount  int     `json:"seller_count"`
	TotalQty     int     `json:"total_qty"`
	RetailGapPct float64 `json:"retail_gap_pct"`
	Score        float64 `json:"score"`
	SnappedAt    string  `json:"snapped_at"`
}

// SourceRow is a configured source CLI.
type SourceRow struct {
	Name       string
	BinaryPath string
	Enabled    bool
	FXRate     float64
}

func DefaultPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "pokemon-tracker", "tracker.db")
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("creating db dir: %w", err)
	}
	db, err := sql.Open("sqlite", path+"?_busy_timeout=5000&_journal_mode=WAL")
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrating schema: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }
func (s *Store) DB() *sql.DB  { return s.db }

func (s *Store) migrate(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS box_listings (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			product_id TEXT NOT NULL,
			product_name TEXT NOT NULL,
			source TEXT NOT NULL,
			price_nzd REAL NOT NULL,
			velocity REAL DEFAULT 0,
			seller_count INTEGER DEFAULT 0,
			total_qty INTEGER DEFAULT 0,
			retail_gap_pct REAL DEFAULT 0,
			source_score REAL DEFAULT 0,
			snapped_at TEXT NOT NULL,
			created_at TEXT DEFAULT (datetime('now'))
		)`,
		`CREATE INDEX IF NOT EXISTS idx_listings_product ON box_listings(product_id)`,
		`CREATE INDEX IF NOT EXISTS idx_listings_snapped ON box_listings(snapped_at)`,
		`CREATE TABLE IF NOT EXISTS watchlist (
			product_id TEXT PRIMARY KEY,
			product_name TEXT NOT NULL,
			price_alert_nzd REAL,
			enabled INTEGER DEFAULT 1,
			added_at TEXT DEFAULT (datetime('now'))
		)`,
		`CREATE TABLE IF NOT EXISTS alert_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			product_id TEXT NOT NULL,
			alert_type TEXT NOT NULL,
			message TEXT NOT NULL,
			sent_at TEXT DEFAULT (datetime('now'))
		)`,
		`CREATE TABLE IF NOT EXISTS sources (
			name TEXT PRIMARY KEY,
			binary_path TEXT NOT NULL,
			enabled INTEGER DEFAULT 1,
			fx_rate REAL DEFAULT 1.0
		)`,
		`CREATE TABLE IF NOT EXISTS drop_listings (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			sku TEXT NOT NULL,
			name TEXT NOT NULL,
			source TEXT NOT NULL DEFAULT 'pokemoncenter',
			url TEXT,
			available INTEGER DEFAULT 1,
			price_usd REAL DEFAULT 0,
			price_nzd REAL DEFAULT 0,
			event_type TEXT NOT NULL,
			detected_at TEXT NOT NULL,
			created_at TEXT DEFAULT (datetime('now'))
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_drop_sku_event ON drop_listings(sku, event_type, detected_at)`,
		`CREATE TABLE IF NOT EXISTS retail_stock (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			product_name TEXT NOT NULL,
			site TEXT NOT NULL,
			url TEXT,
			price_nzd REAL NOT NULL,
			in_stock INTEGER NOT NULL DEFAULT 0,
			location TEXT,
			snapped_at TEXT NOT NULL DEFAULT (datetime('now')),
			created_at TEXT DEFAULT (datetime('now'))
		)`,
		`CREATE INDEX IF NOT EXISTS idx_retail_product ON retail_stock(product_name, site)`,
		`CREATE INDEX IF NOT EXISTS idx_retail_snapped ON retail_stock(snapped_at)`,
		`CREATE TABLE IF NOT EXISTS product_aliases (
			retail_name    TEXT NOT NULL,
			canonical_name TEXT NOT NULL,
			PRIMARY KEY (retail_name)
		)`,
		`CREATE TABLE IF NOT EXISTS sentiment_scores (
			product_name  TEXT NOT NULL PRIMARY KEY,
			score         REAL NOT NULL,
			post_count    INTEGER NOT NULL,
			computed_at   TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS api_spend (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			service     TEXT NOT NULL,
			month       TEXT NOT NULL,
			amount_usd  REAL NOT NULL DEFAULT 0,
			updated_at  TEXT NOT NULL DEFAULT (datetime('now'))
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_api_spend_month ON api_spend(service, month)`,
		`CREATE TABLE IF NOT EXISTS sentiment_history (
			id               INTEGER PRIMARY KEY AUTOINCREMENT,
			product_name     TEXT NOT NULL,
			score            REAL NOT NULL,
			post_count       INTEGER NOT NULL DEFAULT 0,
			posts_cutoff_ts  INTEGER NOT NULL,
			computed_at      TEXT NOT NULL DEFAULT (datetime('now'))
		)`,
		`CREATE INDEX IF NOT EXISTS idx_sent_hist_product_time ON sentiment_history(product_name, computed_at)`,
		`CREATE TABLE IF NOT EXISTS signal_outcomes (
			id                       INTEGER PRIMARY KEY AUTOINCREMENT,
			product_name             TEXT NOT NULL,
			alert_type               TEXT NOT NULL,
			alerted_at               TEXT NOT NULL,
			price_at_alert           REAL,
			sentiment_at_alert       REAL,
			divergence_at_alert      REAL,
			velocity_at_alert        REAL,
			supply_rising_at_alert   INTEGER,
			sentiment_delta_at_alert REAL,
			outcome_checked          INTEGER NOT NULL DEFAULT 0,
			outcome_label            INTEGER,
			price_7d_later           REAL,
			checked_at               TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_outcomes_pending ON signal_outcomes(outcome_checked, alerted_at)`,
		`CREATE TABLE IF NOT EXISTS portfolio (
			id                 INTEGER PRIMARY KEY AUTOINCREMENT,
			card_id            TEXT NOT NULL,
			card_name          TEXT NOT NULL,
			set_name           TEXT NOT NULL,
			set_number         TEXT NOT NULL,
			image_url          TEXT NOT NULL DEFAULT '',
			quantity           INTEGER NOT NULL DEFAULT 1,
			condition          TEXT NOT NULL DEFAULT 'NM',
			purchase_price_nzd REAL DEFAULT 0,
			added_at           TEXT NOT NULL DEFAULT (datetime('now'))
		)`,
		`CREATE TABLE IF NOT EXISTS card_prices (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			card_id    TEXT NOT NULL,
			source     TEXT NOT NULL,
			price_nzd  REAL NOT NULL,
			snapped_at TEXT NOT NULL DEFAULT (datetime('now'))
		)`,
		`CREATE INDEX IF NOT EXISTS idx_card_prices_card ON card_prices(card_id, snapped_at)`,
		`CREATE TABLE IF NOT EXISTS portfolio_snapshots (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			value_nzd  REAL NOT NULL,
			card_count INTEGER NOT NULL,
			snapped_at TEXT NOT NULL DEFAULT (datetime('now'))
		)`,
	}
	for _, s2 := range stmts {
		if _, err := s.db.ExecContext(ctx, s2); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) InsertListing(ctx context.Context, b BoxListing) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO box_listings (product_id, product_name, source, price_nzd, velocity,
			seller_count, total_qty, retail_gap_pct, source_score, snapped_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		b.ProductID, b.ProductName, b.Source, b.PriceNZD, b.Velocity,
		b.SellerCount, b.TotalQty, b.RetailGapPct, b.Score, b.SnappedAt,
	)
	return err
}

// EbayProductIDs returns a set of all product_ids for eBay sources (both
// legacy source='ebay_sold' and current source='ebay'), used to skip
// re-insertion of listings we've already stored.
func (s *Store) EbayProductIDs(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT product_id FROM box_listings WHERE source IN ('ebay', 'ebay_sold')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// EbayListingCounts returns a map of product_name → count of eBay listings
// stored in the last 7 days (active snapshot window).
func (s *Store) EbayListingCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT product_name, COUNT(*)
		FROM box_listings
		WHERE source IN ('ebay', 'ebay_sold')
		  AND snapped_at >= datetime('now', '-7 days')
		GROUP BY product_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var name string
		var count int
		if err := rows.Scan(&name, &count); err != nil {
			return nil, err
		}
		out[name] = count
	}
	return out, rows.Err()
}

// PortfolioCard is one entry in the user's card collection.
type PortfolioCard struct {
	ID               int64   `json:"id"`
	CardID           string  `json:"card_id"`
	CardName         string  `json:"card_name"`
	SetName          string  `json:"set_name"`
	SetNumber        string  `json:"set_number"`
	ImageURL         string  `json:"image_url"`
	Quantity         int     `json:"quantity"`
	Condition        string  `json:"condition"`
	PurchasePriceNZD float64 `json:"purchase_price_nzd"`
	CurrentPriceNZD  float64 `json:"current_price_nzd"`
	AddedAt          string  `json:"added_at"`
}

// PortfolioSnapshot records total portfolio value at a point in time.
type PortfolioSnapshot struct {
	ValueNZD  float64 `json:"value_nzd"`
	CardCount int     `json:"card_count"`
	SnappedAt string  `json:"snapped_at"`
}

func (s *Store) AddPortfolioCard(ctx context.Context, c PortfolioCard) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO portfolio (card_id, card_name, set_name, set_number, image_url, quantity, condition, purchase_price_nzd)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		c.CardID, c.CardName, c.SetName, c.SetNumber, c.ImageURL, c.Quantity, c.Condition, c.PurchasePriceNZD,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) GetPortfolio(ctx context.Context) ([]PortfolioCard, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.card_id, p.card_name, p.set_name, p.set_number, p.image_url,
		       p.quantity, p.condition, p.purchase_price_nzd, p.added_at,
		       COALESCE((SELECT price_nzd FROM card_prices WHERE card_id = p.card_id ORDER BY snapped_at DESC LIMIT 1), 0)
		FROM portfolio p ORDER BY p.added_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PortfolioCard
	for rows.Next() {
		var c PortfolioCard
		if err := rows.Scan(&c.ID, &c.CardID, &c.CardName, &c.SetName, &c.SetNumber, &c.ImageURL,
			&c.Quantity, &c.Condition, &c.PurchasePriceNZD, &c.AddedAt, &c.CurrentPriceNZD); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) UpdatePortfolioCard(ctx context.Context, id int64, quantity int, condition string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE portfolio SET quantity=?, condition=? WHERE id=?`, quantity, condition, id)
	return err
}

func (s *Store) DeletePortfolioCard(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM portfolio WHERE id=?`, id)
	return err
}

func (s *Store) UpsertCardPrice(ctx context.Context, cardID, source string, priceNZD float64) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO card_prices (card_id, source, price_nzd) VALUES (?, ?, ?)`,
		cardID, source, priceNZD)
	return err
}

func (s *Store) GetCardPrice(ctx context.Context, cardID string) (float64, error) {
	var price float64
	err := s.db.QueryRowContext(ctx, `
		SELECT price_nzd FROM card_prices WHERE card_id=? ORDER BY snapped_at DESC LIMIT 1`, cardID,
	).Scan(&price)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return price, err
}

func (s *Store) InsertPortfolioSnapshot(ctx context.Context, valueNZD float64, cardCount int) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO portfolio_snapshots (value_nzd, card_count) VALUES (?, ?)`, valueNZD, cardCount)
	return err
}

func (s *Store) GetPortfolioSnapshots(ctx context.Context, days int) ([]PortfolioSnapshot, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT value_nzd, card_count, snapped_at FROM portfolio_snapshots
		WHERE snapped_at >= datetime('now', ? || ' days') ORDER BY snapped_at ASC`,
		fmt.Sprintf("-%d", days))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PortfolioSnapshot
	for rows.Next() {
		var p PortfolioSnapshot
		if err := rows.Scan(&p.ValueNZD, &p.CardCount, &p.SnappedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PortfolioTotalValue computes current total value from portfolio × latest card prices.
func (s *Store) PortfolioTotalValue(ctx context.Context) (float64, int, error) {
	cards, err := s.GetPortfolio(ctx)
	if err != nil {
		return 0, 0, err
	}
	var total float64
	var count int
	for _, c := range cards {
		total += c.CurrentPriceNZD * float64(c.Quantity)
		count += c.Quantity
	}
	return total, count, nil
}

// GetLatestListings returns the most recent snapshot per (product_id, source).
func (s *Store) GetLatestListings(ctx context.Context) ([]BoxListing, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT product_id, product_name, source, price_nzd, velocity,
			seller_count, total_qty, retail_gap_pct, source_score, snapped_at
		FROM box_listings
		WHERE (product_id, source, snapped_at) IN (
			SELECT product_id, source, MAX(snapped_at) FROM box_listings GROUP BY product_id, source
		)
		ORDER BY product_name, source
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BoxListing
	for rows.Next() {
		var b BoxListing
		if err := rows.Scan(&b.ProductID, &b.ProductName, &b.Source, &b.PriceNZD, &b.Velocity,
			&b.SellerCount, &b.TotalQty, &b.RetailGapPct, &b.Score, &b.SnappedAt); err != nil {
			continue
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) GetSources(ctx context.Context) ([]SourceRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name, binary_path, enabled, fx_rate FROM sources ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SourceRow
	for rows.Next() {
		var r SourceRow
		var enabled int
		if err := rows.Scan(&r.Name, &r.BinaryPath, &enabled, &r.FXRate); err != nil {
			continue
		}
		r.Enabled = enabled == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpsertSource(ctx context.Context, r SourceRow) error {
	enabled := 0
	if r.Enabled {
		enabled = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sources (name, binary_path, enabled, fx_rate) VALUES (?, ?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET binary_path=excluded.binary_path,
			enabled=excluded.enabled, fx_rate=excluded.fx_rate`,
		r.Name, r.BinaryPath, enabled, r.FXRate,
	)
	return err
}

func (s *Store) AlertSentWithin24h(ctx context.Context, productID, alertType string) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM alert_log
		WHERE product_id=? AND alert_type=?
		  AND sent_at >= datetime('now', '-24 hours')
	`, productID, alertType).Scan(&count)
	return count > 0, err
}

func (s *Store) InsertAlertLog(ctx context.Context, productID, alertType, message string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO alert_log (product_id, alert_type, message) VALUES (?, ?, ?)`,
		productID, alertType, message,
	)
	return err
}

func (s *Store) GetWatchlist(ctx context.Context) ([]WatchlistRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT product_id, product_name, COALESCE(price_alert_nzd, 0), enabled, added_at
		FROM watchlist ORDER BY product_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WatchlistRow
	for rows.Next() {
		var r WatchlistRow
		var enabled int
		if err := rows.Scan(&r.ProductID, &r.ProductName, &r.PriceAlertNZD, &enabled, &r.AddedAt); err != nil {
			continue
		}
		r.Enabled = enabled == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

// WatchlistRow is a watchlisted box.
type WatchlistRow struct {
	ProductID     string  `json:"product_id"`
	ProductName   string  `json:"product_name"`
	PriceAlertNZD float64 `json:"price_alert_nzd"`
	Enabled       bool    `json:"enabled"`
	AddedAt       string  `json:"added_at"`
}

func (s *Store) UpsertWatchlistItem(ctx context.Context, r WatchlistRow) error {
	enabled := 0
	if r.Enabled {
		enabled = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO watchlist (product_id, product_name, price_alert_nzd, enabled, added_at)
		VALUES (?, ?, ?, ?, datetime('now'))
		ON CONFLICT(product_id) DO UPDATE SET
			product_name=excluded.product_name,
			price_alert_nzd=excluded.price_alert_nzd,
			enabled=excluded.enabled`,
		r.ProductID, r.ProductName, r.PriceAlertNZD, enabled,
	)
	return err
}

func (s *Store) DeleteWatchlistItem(ctx context.Context, productID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM watchlist WHERE product_id=?`, productID)
	return err
}

// AlertRow is a row from alert_log.
type AlertRow struct {
	ProductID string
	AlertType string
	Message   string
	SentAt    string
}

// GetRecentAlerts returns the n most recent alert_log rows.
func (s *Store) GetRecentAlerts(ctx context.Context, n int) ([]AlertRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT product_id, alert_type, message, sent_at FROM alert_log
		ORDER BY sent_at DESC LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AlertRow
	for rows.Next() {
		var r AlertRow
		if err := rows.Scan(&r.ProductID, &r.AlertType, &r.Message, &r.SentAt); err != nil {
			continue
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LastSyncPerSource returns the most recent snapped_at per source across box_listings and retail_stock.
func (s *Store) LastSyncPerSource(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT source, MAX(snapped_at) FROM box_listings GROUP BY source
		UNION ALL
		SELECT site, MAX(snapped_at) FROM retail_stock GROUP BY site`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var src, ts string
		if err := rows.Scan(&src, &ts); err != nil {
			continue
		}
		// Keep the most recent if a source appears in both tables
		if existing, ok := out[src]; !ok || ts > existing {
			out[src] = ts
		}
	}
	return out, rows.Err()
}

// DropListing is a Pokemon Center drop/restock event.
type DropListing struct {
	SKU        string
	Name       string
	Source     string
	URL        string
	Available  bool
	PriceUSD   float64
	PriceNZD   float64
	EventType  string
	DetectedAt string
}

// InsertDropListing upserts a drop event (idempotent by sku+event_type+detected_at).
func (s *Store) InsertDropListing(ctx context.Context, d DropListing) error {
	avail := 0
	if d.Available {
		avail = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO drop_listings
			(sku, name, source, url, available, price_usd, price_nzd, event_type, detected_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.SKU, d.Name, d.Source, d.URL, avail, d.PriceUSD, d.PriceNZD, d.EventType, d.DetectedAt,
	)
	return err
}

// GetRecentDrops returns drop events newer than cutoff (RFC3339 string).
func (s *Store) GetRecentDrops(ctx context.Context, since string) ([]DropListing, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT sku, name, source, COALESCE(url,''), available, price_usd, price_nzd, event_type, detected_at
		FROM drop_listings WHERE detected_at >= ? ORDER BY detected_at DESC`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DropListing
	for rows.Next() {
		var d DropListing
		var avail int
		if err := rows.Scan(&d.SKU, &d.Name, &d.Source, &d.URL, &avail,
			&d.PriceUSD, &d.PriceNZD, &d.EventType, &d.DetectedAt); err != nil {
			continue
		}
		d.Available = avail == 1
		out = append(out, d)
	}
	return out, rows.Err()
}

// RetailStockRow is a snapshot of a box's availability at an NZ retail site.
type RetailStockRow struct {
	ProductName string  `json:"product_name"`
	Site        string  `json:"site"`
	URL         string  `json:"url"`
	PriceNZD    float64 `json:"price_nzd"`
	InStock     bool    `json:"in_stock"`
	Location    string  `json:"location"`
	SnappedAt   string  `json:"snapped_at"`
}

// UpsertRetailStock inserts or replaces a retail stock snapshot.
func (s *Store) UpsertRetailStock(ctx context.Context, r RetailStockRow) error {
	inStock := 0
	if r.InStock {
		inStock = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO retail_stock (product_name, site, url, price_nzd, in_stock, location, snapped_at)
		VALUES (?, ?, ?, ?, ?, ?, datetime('now'))
		`,
		r.ProductName, r.Site, r.URL, r.PriceNZD, inStock, r.Location,
	)
	return err
}

// GetLatestRetailStock returns the most recent stock row per (product_name, site).
func (s *Store) GetLatestRetailStock(ctx context.Context, productName string) ([]RetailStockRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT product_name, site, COALESCE(url,''), price_nzd, in_stock, COALESCE(location,''), snapped_at
		FROM retail_stock
		WHERE product_name = ?
		  AND (product_name, site, snapped_at) IN (
			SELECT product_name, site, MAX(snapped_at) FROM retail_stock
			WHERE product_name = ? GROUP BY site
		  )
		ORDER BY site`, productName, productName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RetailStockRow
	for rows.Next() {
		var r RetailStockRow
		var inStock int
		if err := rows.Scan(&r.ProductName, &r.Site, &r.URL, &r.PriceNZD, &inStock, &r.Location, &r.SnappedAt); err != nil {
			continue
		}
		r.InStock = inStock == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetAllLatestRetailStock returns the most recent stock row per (product_name, site) across all products.
func (s *Store) GetAllLatestRetailStock(ctx context.Context) ([]RetailStockRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT product_name, site, COALESCE(url,''), price_nzd, in_stock, COALESCE(location,''), snapped_at
		FROM retail_stock
		WHERE (product_name, site, snapped_at) IN (
			SELECT product_name, site, MAX(snapped_at) FROM retail_stock GROUP BY product_name, site
		)
		ORDER BY product_name, site`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RetailStockRow
	for rows.Next() {
		var r RetailStockRow
		var inStock int
		if err := rows.Scan(&r.ProductName, &r.Site, &r.URL, &r.PriceNZD, &inStock, &r.Location, &r.SnappedAt); err != nil {
			continue
		}
		r.InStock = inStock == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

// PreviousRetailStockStatus returns the in_stock value from the second-most-recent snapshot for a (product, site).
func (s *Store) PreviousRetailStockStatus(ctx context.Context, productName, site string) (bool, error) {
	var inStock int
	err := s.db.QueryRowContext(ctx, `
		SELECT in_stock FROM retail_stock
		WHERE product_name=? AND site=?
		ORDER BY snapped_at DESC LIMIT 1 OFFSET 1`,
		productName, site,
	).Scan(&inStock)
	if err != nil {
		return false, err
	}
	return inStock == 1, nil
}

// AllRetailProductNames returns every distinct product_name in retail_stock.
func (s *Store) AllRetailProductNames(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT product_name FROM retail_stock ORDER BY product_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			continue
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// PriceHistory returns box_listing snapshots for a product over the last n days.
type PricePoint struct {
	Source    string
	PriceNZD  float64
	SnappedAt string
}

func (s *Store) PriceHistory(ctx context.Context, productName string, days int) ([]PricePoint, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT source, price_nzd, snapped_at FROM box_listings
		WHERE product_name = ?
		  AND snapped_at >= datetime('now', ? || ' days')
		ORDER BY snapped_at ASC`,
		productName, fmt.Sprintf("-%d", days),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PricePoint
	for rows.Next() {
		var p PricePoint
		if err := rows.Scan(&p.Source, &p.PriceNZD, &p.SnappedAt); err != nil {
			continue
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// AliasRow maps a retail product name to a canonical TCGPlayer product name.
type AliasRow struct {
	RetailName    string
	CanonicalName string
}

func (s *Store) UpsertAlias(ctx context.Context, retailName, canonicalName string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO product_aliases (retail_name, canonical_name) VALUES (?, ?)
		ON CONFLICT(retail_name) DO UPDATE SET canonical_name=excluded.canonical_name`,
		retailName, canonicalName,
	)
	return err
}

func (s *Store) DeleteAlias(ctx context.Context, retailName string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM product_aliases WHERE retail_name=?`, retailName)
	return err
}

func (s *Store) ListAliases(ctx context.Context) ([]AliasRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT retail_name, canonical_name FROM product_aliases ORDER BY retail_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AliasRow
	for rows.Next() {
		var r AliasRow
		if err := rows.Scan(&r.RetailName, &r.CanonicalName); err != nil {
			continue
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ResolveAlias returns the canonical name for a retail name if an alias exists.
func (s *Store) ResolveAlias(ctx context.Context, retailName string) (string, bool, error) {
	var canonical string
	err := s.db.QueryRowContext(ctx, `SELECT canonical_name FROM product_aliases WHERE retail_name=?`, retailName).Scan(&canonical)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return canonical, true, nil
}

// Avg7dPrice returns the average price_nzd for a product over the last 7 days across all sources.
func (s *Store) Avg7dPrice(ctx context.Context, productID string) (float64, error) {
	var avg float64
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(AVG(price_nzd), 0) FROM box_listings
		WHERE product_id=? AND snapped_at >= datetime('now', '-7 days')
	`, productID).Scan(&avg)
	return avg, err
}

// ── Sentiment ─────────────────────────────────────────────────────────────────

func (s *Store) UpsertSentiment(ctx context.Context, productName string, score float64, postCount int) error {
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO sentiment_scores (product_name, score, post_count, computed_at)
		VALUES (?, ?, ?, datetime('now'))
		ON CONFLICT(product_name) DO UPDATE SET
			score=excluded.score,
			post_count=excluded.post_count,
			computed_at=excluded.computed_at`,
		productName, score, postCount,
	); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sentiment_history (product_name, score, post_count, posts_cutoff_ts, computed_at)
		VALUES (?, ?, ?, ?, datetime('now'))`,
		productName, score, postCount, time.Now().Unix(),
	)
	return err
}

// InsertSentimentHistoryAt inserts a backdated sentiment_history row with explicit
// computedAt and postsCutoffTS — used by backfill-sentiment to write historical scores.
func (s *Store) InsertSentimentHistoryAt(ctx context.Context, productName string, score float64, postCount int, postsCutoffTS int64, computedAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sentiment_history (product_name, score, post_count, posts_cutoff_ts, computed_at)
		VALUES (?, ?, ?, ?, ?)`,
		productName, score, postCount, postsCutoffTS,
		computedAt.UTC().Format("2006-01-02 15:04:05"),
	)
	return err
}

// SentimentHistoryNearDate returns true if a sentiment_history row for productName
// already exists within absWindowDays days of targetDate.
func (s *Store) SentimentHistoryNearDate(ctx context.Context, productName string, targetDate time.Time, absWindowDays int) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sentiment_history
		WHERE product_name = ?
		  AND ABS(CAST((julianday(computed_at) - julianday(?)) AS REAL)) <= ?`,
		productName,
		targetDate.UTC().Format("2006-01-02 15:04:05"),
		float64(absWindowDays),
	).Scan(&count)
	return count > 0, err
}

// GetSentimentAge returns hours since last score for a product, or 9999 if never scored.
func (s *Store) GetSentimentAge(ctx context.Context, productName string) (float64, error) {
	var computedAt string
	err := s.db.QueryRowContext(ctx,
		`SELECT computed_at FROM sentiment_scores WHERE product_name=?`, productName,
	).Scan(&computedAt)
	if err == sql.ErrNoRows {
		return 9999, nil
	}
	if err != nil {
		return 9999, err
	}
	t, err := time.Parse("2006-01-02 15:04:05", computedAt)
	if err != nil {
		return 9999, nil
	}
	return time.Since(t).Hours(), nil
}

func (s *Store) GetAllSentiment(ctx context.Context) (map[string]float64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT product_name, score FROM sentiment_scores`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var name string
		var score float64
		if err := rows.Scan(&name, &score); err != nil {
			continue
		}
		out[name] = score
	}
	return out, rows.Err()
}

// SupplyPoint is a total-quantity snapshot across all sources at a point in time.
type SupplyPoint struct {
	TotalQty  int
	SnappedAt string
}

// SupplyHistory returns summed total_qty across all sources per snapshot time for a product.
func (s *Store) SupplyHistory(ctx context.Context, productName string, days int) ([]SupplyPoint, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT COALESCE(SUM(total_qty), 0), snapped_at FROM box_listings
		WHERE product_name = ? AND snapped_at >= datetime('now', ? || ' days')
		GROUP BY snapped_at ORDER BY snapped_at ASC`,
		productName, fmt.Sprintf("-%d", days),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SupplyPoint
	for rows.Next() {
		var p SupplyPoint
		if err := rows.Scan(&p.TotalQty, &p.SnappedAt); err != nil {
			continue
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ── API spend tracking ────────────────────────────────────────────────────────

// AddAPISpend records additional spend for a service in the current month.
// Returns the new month total.
func (s *Store) AddAPISpend(ctx context.Context, service string, amountUSD float64) (float64, error) {
	month := time.Now().Format("2006-01")
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO api_spend (service, month, amount_usd, updated_at)
		VALUES (?, ?, ?, datetime('now'))
		ON CONFLICT(service, month) DO UPDATE SET
			amount_usd = amount_usd + excluded.amount_usd,
			updated_at = excluded.updated_at`,
		service, month, amountUSD,
	)
	if err != nil {
		return 0, err
	}
	var total float64
	s.db.QueryRowContext(ctx, `SELECT amount_usd FROM api_spend WHERE service=? AND month=?`, service, month).Scan(&total)
	return total, nil
}

// GetAPISpend returns the current month's spend for a service.
func (s *Store) GetAPISpend(ctx context.Context, service string) (float64, error) {
	month := time.Now().Format("2006-01")
	var total float64
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(amount_usd, 0) FROM api_spend WHERE service=? AND month=?`,
		service, month,
	).Scan(&total)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return total, err
}

// ── Sentiment history ─────────────────────────────────────────────────────────

// SentimentPoint is one timestamped entry from sentiment_history.
// posts_cutoff_ts records the Unix epoch used as the Reddit `before=` guard,
// proving no future posts were included in this score.
type SentimentPoint struct {
	Score         float64
	PostsCutoffTS int64
	ComputedAt    string
}

// GetSentimentHistory returns timestamped sentiment scores for a product within the last N days.
func (s *Store) GetSentimentHistory(ctx context.Context, productName string, days int) ([]SentimentPoint, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT score, posts_cutoff_ts, computed_at FROM sentiment_history
		WHERE product_name = ?
		  AND computed_at >= datetime('now', ? || ' days')
		ORDER BY computed_at ASC`,
		productName, fmt.Sprintf("-%d", days),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SentimentPoint
	for rows.Next() {
		var p SentimentPoint
		if err := rows.Scan(&p.Score, &p.PostsCutoffTS, &p.ComputedAt); err != nil {
			continue
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetSentimentDelta returns (currentScore - oldScore, oldScore, ok, err).
// Compares sentiment_scores to the most recent sentiment_history row that is
// at least lookbackDays old. ok=false means insufficient history.
func (s *Store) GetSentimentDelta(ctx context.Context, productName string, lookbackDays int) (delta, prevScore float64, ok bool, err error) {
	var currentScore float64
	err = s.db.QueryRowContext(ctx,
		`SELECT score FROM sentiment_scores WHERE product_name=?`, productName,
	).Scan(&currentScore)
	if err == sql.ErrNoRows {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, err
	}
	err = s.db.QueryRowContext(ctx, `
		SELECT score FROM sentiment_history
		WHERE product_name = ?
		  AND computed_at <= datetime('now', ? || ' days')
		ORDER BY computed_at DESC LIMIT 1`,
		productName, fmt.Sprintf("-%d", lookbackDays),
	).Scan(&prevScore)
	if err == sql.ErrNoRows {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, err
	}
	return currentScore - prevScore, prevScore, true, nil
}

// ── Signal outcomes ───────────────────────────────────────────────────────────

// SignalOutcomeRow records features at alert-fire time and the 7-day outcome label.
type SignalOutcomeRow struct {
	ID                    int
	ProductName           string
	AlertType             string
	AlertedAt             string
	PriceAtAlert          float64
	SentimentAtAlert      float64
	DivergenceAtAlert     float64
	VelocityAtAlert       float64
	SupplyRisingAtAlert   int
	SentimentDeltaAtAlert float64
	OutcomeChecked        int
	OutcomeLabel          *int
	Price7dLater          *float64
	CheckedAt             *string
}

func (s *Store) InsertSignalOutcome(ctx context.Context, row SignalOutcomeRow) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO signal_outcomes
			(product_name, alert_type, alerted_at, price_at_alert,
			 sentiment_at_alert, divergence_at_alert, velocity_at_alert,
			 supply_rising_at_alert, sentiment_delta_at_alert)
		VALUES (?, ?, datetime('now'), ?, ?, ?, ?, ?, ?)`,
		row.ProductName, row.AlertType,
		row.PriceAtAlert, row.SentimentAtAlert, row.DivergenceAtAlert,
		row.VelocityAtAlert, row.SupplyRisingAtAlert, row.SentimentDeltaAtAlert,
	)
	return err
}

func (s *Store) GetPendingOutcomes(ctx context.Context, olderThanDays int) ([]SignalOutcomeRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, product_name, alert_type, alerted_at,
		       price_at_alert, sentiment_at_alert, divergence_at_alert,
		       velocity_at_alert, supply_rising_at_alert, sentiment_delta_at_alert
		FROM signal_outcomes
		WHERE outcome_checked = 0
		  AND alerted_at <= datetime('now', ? || ' days')
		ORDER BY alerted_at ASC`,
		fmt.Sprintf("-%d", olderThanDays),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SignalOutcomeRow
	for rows.Next() {
		var r SignalOutcomeRow
		if err := rows.Scan(
			&r.ID, &r.ProductName, &r.AlertType, &r.AlertedAt,
			&r.PriceAtAlert, &r.SentimentAtAlert, &r.DivergenceAtAlert,
			&r.VelocityAtAlert, &r.SupplyRisingAtAlert, &r.SentimentDeltaAtAlert,
		); err != nil {
			continue
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpdateOutcome(ctx context.Context, id, label int, price7d float64) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE signal_outcomes
		SET outcome_checked=1, outcome_label=?, price_7d_later=?, checked_at=datetime('now')
		WHERE id=?`,
		label, price7d, id,
	)
	return err
}

func (s *Store) GetLabeledOutcomes(ctx context.Context) ([]SignalOutcomeRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, product_name, alert_type, alerted_at,
		       price_at_alert, sentiment_at_alert, divergence_at_alert,
		       velocity_at_alert, supply_rising_at_alert, sentiment_delta_at_alert,
		       outcome_checked, outcome_label, price_7d_later, checked_at
		FROM signal_outcomes
		WHERE outcome_checked = 1
		ORDER BY alerted_at ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SignalOutcomeRow
	for rows.Next() {
		var r SignalOutcomeRow
		var label sql.NullInt64
		var price7d sql.NullFloat64
		var checkedAt sql.NullString
		if err := rows.Scan(
			&r.ID, &r.ProductName, &r.AlertType, &r.AlertedAt,
			&r.PriceAtAlert, &r.SentimentAtAlert, &r.DivergenceAtAlert,
			&r.VelocityAtAlert, &r.SupplyRisingAtAlert, &r.SentimentDeltaAtAlert,
			&r.OutcomeChecked, &label, &price7d, &checkedAt,
		); err != nil {
			continue
		}
		if label.Valid {
			v := int(label.Int64)
			r.OutcomeLabel = &v
		}
		if price7d.Valid {
			r.Price7dLater = &price7d.Float64
		}
		if checkedAt.Valid {
			r.CheckedAt = &checkedAt.String
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AvgPriceInWindow returns AVG(price_nzd) from box_listings in the half-open
// window (afterAt, beforeAt] for a product. Returns 0 if no rows exist.
func (s *Store) AvgPriceInWindow(ctx context.Context, productName, afterAt, beforeAt string) (float64, error) {
	var avg float64
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(AVG(price_nzd), 0) FROM box_listings
		WHERE product_name = ?
		  AND snapped_at > ?
		  AND snapped_at <= ?`,
		productName, afterAt, beforeAt,
	).Scan(&avg)
	return avg, err
}
