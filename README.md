# Pokemon TCG Box Tracker

A market intelligence tool for Pokemon TCG sealed box reselling in New Zealand (Auckland). Aggregates pricing from multiple sources, ranks boxes by demand, and sends Pushover alerts for arbitrage opportunities and restocks.

![License](https://img.shields.io/badge/license-MIT-blue.svg)

## Features

- **Multi-source pricing** — eBay NZ, JB Hi-Fi, The Warehouse, Kmart, Farmers, Card Merchant NZ, Pokemon Center
- **Demand ranking** — weighted score: 45% sales volume + 35% trend velocity + 20% price vs retail
- **Glassmorphic web UI** — market dashboard, product detail pages, portfolio tracker, retail stock, alerts
- **Portfolio tracking** — add holdings, track P&L vs eBay market price, real history chart
- **Pushover alerts** — trend spikes, arbitrage opportunities, price drops on watchlisted items, restocks
- **Auto-sync** — background sync every 6h when the API server is running

## Stack

- **Backend:** Go CLI (`cobra`) exposing a REST API via `chi`
- **Database:** SQLite (`modernc.org/sqlite` — no CGo)
- **Frontend:** Next.js 16 (App Router), Recharts, Tailwind CSS
- **Scrapers:** Node.js with Playwright stealth

## Project Structure

```
.
├── main.go                  # CLI entrypoint
├── internal/
│   ├── cli/                 # All commands (serve, sync, alert, rank, …)
│   └── store/               # SQLite store + migrations
├── web/                     # Next.js frontend
│   ├── app/                 # App Router pages
│   ├── components/          # UI components
│   └── lib/                 # API client, server actions, utilities
└── scrapers/                # Node.js Playwright scrapers
```

## Quick Start

### Prerequisites

- Go 1.22+
- Node.js 20+
- Pushover account (for alerts)
- eBay Developer account (for live auction prices)

### 1. Build

```bash
go build -o pokemon-tracker .
```

### 2. Configure credentials

Create `~/.config/pokemon-tracker/env`:

```bash
export PUSHOVER_TOKEN="your_pushover_app_token"
export PUSHOVER_USER="your_pushover_user_key"
export EBAY_CLIENT_ID="your_ebay_app_id"
export EBAY_CLIENT_SECRET="your_ebay_cert_id"
```

### 3. Run the API server

```bash
source ~/.config/pokemon-tracker/env
API_TOKEN=your_secret_token ./pokemon-tracker serve --port 8080
```

The server auto-syncs all data sources every 6 hours and sends alerts automatically.

### 4. Run the web UI

```bash
cd web
cp .env.local.example .env.local   # set API_URL and API_TOKEN
npm install
npm run dev
# → http://localhost:3001
```

## CLI Commands

| Command | Description |
|---------|-------------|
| `serve` | Start the HTTP API server with auto-sync |
| `sync` | Pull latest eBay sold listings |
| `ebay-sync` | Sync active eBay listings (Browse API) |
| `retail-sync` | Scrape NZ retail sites for current stock and prices |
| `alert` | Evaluate alert rules and send Pushover notifications |
| `rank` | Print current demand rankings to stdout |
| `dashboard` | Live terminal dashboard |
| `watchlist add <name>` | Add a product to your watchlist |

## Alert Rules

| Alert | Trigger | Who |
|-------|---------|-----|
| `trend_spike` | Velocity > 15% across sources | All products |
| `arbitrage` | Trading > 20% above retail | All products |
| `price_drop` | Price dropped > 10% vs 7-day average | Watchlisted only |
| `hype_spike` | Sentiment divergence signal (sentiment vs price z-score) | In-stock products |
| `back_in_stock` | Top-5 ranked box restocked at retail | Top 5 |

Alerts are deduplicated — same product + type fires at most once per 24 hours.

## Data Sources

| Source | Method | Notes |
|--------|--------|-------|
| eBay NZ | eBay Browse API | Active listings, requires API key |
| JB Hi-Fi | Algolia API | |
| The Warehouse | Playwright stealth | |
| Kmart | Constructor.io API | |
| Farmers | Constructor.io API | |
| Card Merchant NZ | Shopify storefront API | |
| Pokemon Center | Static JSON | Blocked by Incapsula — manual updates |
| Mighty Ape | — | Blocked by DataDome |

## License

MIT — see [LICENSE](LICENSE).
