const API_URL = process.env.API_URL ?? "http://localhost:8080";
const API_TOKEN = process.env.API_TOKEN ?? "";

async function apiFetch<T>(path: string, revalidate = 300): Promise<T> {
  const res = await fetch(`${API_URL}${path}`, {
    headers: { Authorization: `Bearer ${API_TOKEN}` },
    next: { revalidate },
  });
  if (!res.ok) throw new Error(`API ${path} → ${res.status}`);
  return res.json();
}

export interface RankedItem {
  rank: number;
  product_name: string;
  sources: string;
  avg_price_nzd: number;
  score: number;
  velocity: number;
  seller_count: number;
  retail_gap_pct: number;
  ebay_listings: number;
}

export interface AlertRow {
  ProductID: string;
  AlertType: string;
  Message: string;
  SentAt: string;
}

export interface RetailStockRow {
  product_name: string;
  site: string;
  url: string;
  price_nzd: number;
  in_stock: boolean;
  location: string;
  snapped_at: string;
}

export interface PricePoint {
  Source: string;
  PriceNZD: number;
  SnappedAt: string;
}

export interface SentimentPoint {
  Score: number;
  PostsCutoffTS: number;
  ComputedAt: string;
}

export const getRankings = () =>
  apiFetch<RankedItem[]>("/api/v1/rankings", 300);
export const getAlerts = () =>
  apiFetch<AlertRow[]>("/api/v1/alerts", 60);
export const getRetail = () =>
  apiFetch<RetailStockRow[]>("/api/v1/retail", 300);
export interface PortfolioCard {
  id: number;
  card_id: string;
  card_name: string;
  set_name: string;
  set_number: string;
  image_url: string;
  quantity: number;
  condition: string;
  purchase_price_nzd: number;
  current_price_nzd: number;
  added_at: string;
}

export interface PortfolioValue {
  total_nzd: number;
  card_count: number;
  history: Array<{ value_nzd: number; card_count: number; snapped_at: string }>;
}

export const getPriceHistory = (name: string, days = 90) =>
  apiFetch<PricePoint[]>(`/api/v1/products/${encodeURIComponent(name)}/price-history?days=${days}`, 300);
export const getProductSentiment = (name: string, days = 90) =>
  apiFetch<SentimentPoint[]>(`/api/v1/products/${encodeURIComponent(name)}/sentiment?days=${days}`, 300);
export interface WatchlistRow {
  product_id: string;
  product_name: string;
  price_alert_nzd: number;
  enabled: boolean;
  added_at: string;
}

export const getPortfolio = () =>
  apiFetch<PortfolioCard[]>("/api/v1/portfolio", 60);
export const getPortfolioValue = (historyDays = 30) =>
  apiFetch<PortfolioValue>(`/api/v1/portfolio/value?history_days=${historyDays}`, 60);
export const getWatchlist = () =>
  apiFetch<WatchlistRow[]>("/api/v1/watchlist", 60);
