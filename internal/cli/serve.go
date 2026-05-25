// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"pokemon-tracker/internal/store"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/spf13/cobra"
	"golang.org/x/time/rate"
)

// startBackgroundSync re-invokes the current binary to run each sync command
// on a schedule. Sites that require manual HAR capture (kmart, farmers,
// mightyape) are excluded — they need fresh cookies from the user.
func startBackgroundSync(ctx context.Context, dbFile string, interval time.Duration) {
	autoSites := "thewarehouse,cardmerchant,jbhifi,toysworld,pokemoncenter"
	binary := os.Args[0]

	runAll := func() {
		steps := [][]string{
			{"ebay-sync", "--db", dbFile, "--quiet"},
			{"sync", "--db", dbFile, "--quiet"},
			{"retail-sync", "--db", dbFile, "--sites", autoSites, "--quiet"},
			{"alert", "--db", dbFile, "--quiet"},
		}
		for _, args := range steps {
			select {
			case <-ctx.Done():
				return
			default:
			}
			log.Printf("[auto-sync] %s", strings.Join(args[:1], ""))
			cmd := exec.CommandContext(ctx, binary, args...)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			cmd.Env = os.Environ()
			if err := cmd.Run(); err != nil && ctx.Err() == nil {
				log.Printf("[auto-sync] %s failed: %v", args[0], err)
			}
		}
		log.Printf("[auto-sync] cycle complete, next in %s", interval)
	}

	// First run 2 minutes after startup so the server is fully ready
	select {
	case <-time.After(2 * time.Minute):
	case <-ctx.Done():
		return
	}
	runAll()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			runAll()
		case <-ctx.Done():
			return
		}
	}
}

func newServeCmd(flags *rootFlags) *cobra.Command {
	var port int
	var corsOrigin string
	var token string
	var syncInterval time.Duration
	var noAutoSync bool

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the HTTP API server",
		Long: `Serves the pokemon-tracker REST API on the given port.

Requires API_TOKEN env var (or --token flag) for bearer authentication.
All /api/v1/* routes require: Authorization: Bearer <token>`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if token == "" {
				token = os.Getenv("API_TOKEN")
			}
			if token == "" {
				return fmt.Errorf("API_TOKEN env var or --token flag is required")
			}

			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			// Snapshot portfolio value on startup
			go func() {
				ctx := context.Background()
				val, count, err := db.PortfolioTotalValue(ctx)
				if err == nil && count > 0 {
					_ = db.InsertPortfolioSnapshot(ctx, val, count)
				}
			}()

			// Rate limiter for card identify (1 request per 5s globally)
			identifyLimiter := rate.NewLimiter(rate.Every(5*time.Second), 1)

			r := chi.NewRouter()
			r.Use(middleware.RealIP)
			r.Use(middleware.Logger)
			r.Use(middleware.Recoverer)
			r.Use(corsMiddleware(corsOrigin))

			r.Route("/api/v1", func(r chi.Router) {
				r.Use(bearerAuth(token))

				r.Get("/rankings", handleRankings(db))
				r.Get("/retail", handleRetail(db))
				r.Get("/alerts", handleAlerts(db))
				r.Get("/drops", handleDrops(db))
				r.Get("/sentiment", handleSentiment(db))

				r.Get("/products/{name}/price-history", handlePriceHistory(db))
				r.Get("/products/{name}/sentiment", handleProductSentiment(db))

				r.Get("/watchlist", handleGetWatchlist(db))
				r.Post("/watchlist", handleAddWatchlist(db))
				r.Delete("/watchlist/{productId}", handleDeleteWatchlist(db))

				r.Get("/portfolio", handleGetPortfolio(db))
				r.Post("/portfolio", handleAddPortfolioCard(db))
				r.Put("/portfolio/{id}", handleUpdatePortfolioCard(db))
				r.Delete("/portfolio/{id}", handleDeletePortfolioCard(db))
				r.Get("/portfolio/value", handlePortfolioValue(db))

				r.Post("/cards/identify", handleCardIdentify(db, identifyLimiter))
				r.Get("/cards/{pokemontcgId}", handleCardDetail(db))
			})

			r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("ok"))
			})

			addr := fmt.Sprintf(":%d", port)
			srv := &http.Server{
				Addr:         addr,
				Handler:      r,
				ReadTimeout:  30 * time.Second,
				WriteTimeout: 60 * time.Second,
				IdleTimeout:  120 * time.Second,
			}

			logf(flags, "pokemon-tracker API listening on %s", addr)
			if !noAutoSync {
				bgCtx, bgCancel := context.WithCancel(context.Background())
				defer bgCancel()
				go startBackgroundSync(bgCtx, dbPath(flags), syncInterval)
				logf(flags, "auto-sync enabled every %s (first run in 2 min)", syncInterval)
			}

			stop := make(chan os.Signal, 1)
			signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
			go func() {
				if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
					log.Fatalf("server error: %v", err)
				}
			}()
			<-stop
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			return srv.Shutdown(ctx)
		},
	}

	cmd.Flags().IntVar(&port, "port", 8080, "Port to listen on")
	cmd.Flags().StringVar(&corsOrigin, "cors-origin", "*", "Allowed CORS origin")
	cmd.Flags().StringVar(&token, "token", "", "Bearer token for API auth (overrides API_TOKEN env var)")
	cmd.Flags().DurationVar(&syncInterval, "sync-interval", 6*time.Hour, "How often to auto-sync all data sources")
	cmd.Flags().BoolVar(&noAutoSync, "no-auto-sync", false, "Disable background auto-sync")
	return cmd
}

func bearerAuth(token string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth := r.Header.Get("Authorization")
			if auth != "Bearer "+token {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func corsMiddleware(origin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
