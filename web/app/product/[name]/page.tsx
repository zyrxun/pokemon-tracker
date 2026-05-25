import Link from "next/link";
import { ChevronLeft } from "lucide-react";
import {
  getRankings,
  getRetail,
  getPriceHistory,
  getProductSentiment,
  RankedItem,
  RetailStockRow,
  PricePoint,
  SentimentPoint,
} from "@/lib/api";
import { PriceChart } from "@/components/price-chart";
import { getSetLogoUrl } from "@/lib/product-images";

function fmt(n: number) {
  return new Intl.NumberFormat("en-NZ", {
    style: "currency",
    currency: "NZD",
    maximumFractionDigits: 0,
  }).format(n);
}

function ScoreBar({ score }: { score: number }) {
  const pct = Math.round(score * 100);
  return (
    <div className="flex items-center gap-2 mt-2">
      <div className="score-bar-track flex-1">
        <div className="score-bar-fill" style={{ width: `${pct}%` }} />
      </div>
      <span
        style={{ color: "var(--muted-foreground)" }}
        className="text-xs tabular-nums w-7 text-right"
      >
        {pct}
      </span>
    </div>
  );
}

function buildDailyPrices(points: PricePoint[]) {
  const byDay = new Map<string, number[]>();
  for (const p of points) {
    const day = p.SnappedAt.split("T")[0].slice(0, 10);
    const arr = byDay.get(day) ?? [];
    arr.push(p.PriceNZD);
    byDay.set(day, arr);
  }
  return Array.from(byDay.entries())
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([date, prices]) => ({
      date,
      price: Math.round(prices.reduce((s, p) => s + p, 0) / prices.length),
    }));
}

function RetailRow({ row }: { row: RetailStockRow }) {
  return (
    <div className="flex items-center justify-between py-2.5 border-b last:border-0"
      style={{ borderColor: "rgba(255,255,255,0.06)" }}>
      <div>
        <p className="text-sm font-medium">{row.site}</p>
        {row.location && (
          <p style={{ color: "var(--muted-foreground)" }} className="text-[11px]">
            {row.location}
          </p>
        )}
      </div>
      <div className="flex items-center gap-2">
        {row.price_nzd > 0 && (
          <span className="text-sm font-bold tabular-nums">{fmt(row.price_nzd)}</span>
        )}
        {row.in_stock && row.url ? (
          <a
            href={row.url}
            target="_blank"
            rel="noopener noreferrer"
            className="text-[10px] font-semibold px-2 py-1 rounded-md"
            style={{ background: "rgba(16,185,129,0.15)", color: "var(--green)" }}
          >
            In stock ↗
          </a>
        ) : (
          <span
            className="text-[10px] font-medium px-2 py-1 rounded-md"
            style={{ background: "rgba(239,68,68,0.1)", color: "var(--red)" }}
          >
            Out
          </span>
        )}
      </div>
    </div>
  );
}

function SentimentBar({ score }: { score: number }) {
  const pct = Math.round(score * 100);
  const color = pct >= 65 ? "var(--green)" : pct >= 40 ? "#f59e0b" : "var(--red)";
  const label = pct >= 65 ? "Bullish" : pct >= 40 ? "Neutral" : "Bearish";
  return (
    <div className="flex items-center gap-3">
      <div
        className="flex-1 rounded-full overflow-hidden"
        style={{ background: "rgba(255,255,255,0.08)", height: 6 }}
      >
        <div
          className="h-full rounded-full"
          style={{ width: `${pct}%`, background: color }}
        />
      </div>
      <span className="text-xs font-semibold tabular-nums" style={{ color }}>
        {label} · {pct}
      </span>
    </div>
  );
}

interface PageProps {
  params: Promise<{ name: string }>;
}

export default async function ProductPage({ params }: PageProps) {
  const { name: encodedName } = await params;
  const name = decodeURIComponent(encodedName);

  let item: RankedItem | undefined;
  let retailRows: RetailStockRow[] = [];
  let priceHistory: PricePoint[] = [];
  let sentiment: SentimentPoint[] = [];
  let error: string | null = null;

  try {
    const [rankings, retail, history, sent] = await Promise.all([
      getRankings(),
      getRetail(),
      getPriceHistory(name),
      getProductSentiment(name),
    ]);
    item = rankings.find((r) => r.product_name === name);
    retailRows = retail.filter((r) => r.product_name === name);
    priceHistory = history ?? [];
    sentiment = sent ?? [];
  } catch (e) {
    error = e instanceof Error ? e.message : "Failed to load data";
  }

  const chartData = buildDailyPrices(priceHistory);
  const latestSentiment = sentiment.length > 0 ? sentiment[sentiment.length - 1] : null;
  const logoUrl = getSetLogoUrl(name);

  const inStock = retailRows.filter((r) => r.in_stock);
  const outOfStock = retailRows.filter((r) => !r.in_stock);

  return (
    <div className="min-h-dvh relative">
      <div className="hero-glow fixed inset-x-0 top-0 h-72 pointer-events-none" aria-hidden />

      {/* Back nav */}
      <div className="relative pt-12 px-4">
        <Link
          href="/"
          className="inline-flex items-center gap-1 text-sm transition-colors"
          style={{ color: "var(--muted-foreground)" }}
        >
          <ChevronLeft size={16} />
          Market
        </Link>
      </div>

      {error && (
        <div className="glass mx-4 mt-4 px-4 py-3 text-sm" style={{ color: "var(--red)" }}>
          {error}
        </div>
      )}

      {/* Hero */}
      <header className="relative px-4 pt-3 pb-4">
        {logoUrl && (
          <img
            src={logoUrl}
            alt={name}
            className="mb-3 object-contain"
            style={{ maxHeight: 56, maxWidth: "60%" }}
          />
        )}
        <div className="flex items-start justify-between gap-3">
          <h1 className="text-xl font-bold leading-tight flex-1">{name}</h1>
          {item && (
            <span
              className="text-xs font-bold px-2 py-1 rounded-full shrink-0"
              style={{ background: "rgba(124,58,237,0.2)", color: "var(--accent)" }}
            >
              #{item.rank}
            </span>
          )}
        </div>
        {item && (
          <>
            <p className="text-3xl font-bold mt-2 tabular-nums">{fmt(item.avg_price_nzd)}</p>
            <ScoreBar score={item.score} />
            <div
              style={{ color: "var(--muted-foreground)" }}
              className="flex gap-4 text-xs mt-2"
            >
              {item.ebay_listings > 0 && <span>{item.ebay_listings} eBay sold</span>}
              {item.seller_count > 0 && <span>{item.seller_count} sellers</span>}
              {item.velocity !== 0 && (
                <span style={{ color: item.velocity > 0 ? "var(--green)" : "var(--red)" }}>
                  {item.velocity > 0 ? "↑" : "↓"} trending
                </span>
              )}
            </div>
          </>
        )}
      </header>

      {/* Price history */}
      <section className="px-4 mb-4">
        <div className="glass p-4">
          <h2 className="text-xs uppercase tracking-widest mb-4"
            style={{ color: "var(--muted-foreground)" }}>
            90-Day Price History
          </h2>
          <PriceChart data={chartData} />
        </div>
      </section>

      {/* Sentiment */}
      {latestSentiment && (
        <section className="px-4 mb-4">
          <div className="glass p-4">
            <h2
              className="text-xs uppercase tracking-widest mb-3"
              style={{ color: "var(--muted-foreground)" }}
            >
              Community Sentiment
            </h2>
            <SentimentBar score={latestSentiment.Score} />
            <p style={{ color: "var(--muted-foreground)" }} className="text-[10px] mt-2">
              Based on Reddit discussions
            </p>
          </div>
        </section>
      )}

      {/* Retail sources */}
      <section className="px-4 mb-4">
        <div className="glass px-4 pb-1">
          <h2
            className="text-xs uppercase tracking-widest pt-4 pb-2"
            style={{ color: "var(--muted-foreground)" }}
          >
            Retail Sources {retailRows.length > 0 && `(${retailRows.length})`}
          </h2>
          {retailRows.length === 0 ? (
            <p style={{ color: "var(--muted-foreground)" }} className="text-sm pb-4">
              No retail data for this product.
            </p>
          ) : (
            <>
              {inStock.map((r, i) => <RetailRow key={`in-${i}`} row={r} />)}
              {outOfStock.map((r, i) => <RetailRow key={`out-${i}`} row={r} />)}
            </>
          )}
        </div>
      </section>

      {/* eBay stats if available */}
      {item && (item.ebay_listings > 0 || item.seller_count > 0) && (
        <section className="px-4 mb-4">
          <div className="glass p-4">
            <h2
              className="text-xs uppercase tracking-widest mb-3"
              style={{ color: "var(--muted-foreground)" }}
            >
              eBay Activity
            </h2>
            <div className="grid grid-cols-3 gap-3">
              {item.ebay_listings > 0 && (
                <div>
                  <p style={{ color: "var(--muted-foreground)" }} className="text-[10px] uppercase tracking-wide mb-1">
                    Sold
                  </p>
                  <p className="text-lg font-bold">{item.ebay_listings}</p>
                </div>
              )}
              {item.seller_count > 0 && (
                <div>
                  <p style={{ color: "var(--muted-foreground)" }} className="text-[10px] uppercase tracking-wide mb-1">
                    Sellers
                  </p>
                  <p className="text-lg font-bold">{item.seller_count}</p>
                </div>
              )}
              {item.retail_gap_pct !== 0 && (
                <div>
                  <p style={{ color: "var(--muted-foreground)" }} className="text-[10px] uppercase tracking-wide mb-1">
                    vs Retail
                  </p>
                  <p
                    className="text-lg font-bold"
                    style={{ color: item.retail_gap_pct > 0 ? "var(--green)" : "var(--red)" }}
                  >
                    {item.retail_gap_pct > 0 ? "+" : ""}
                    {item.retail_gap_pct.toFixed(1)}%
                  </p>
                </div>
              )}
            </div>
          </div>
        </section>
      )}

      <div className="pb-4" />
    </div>
  );
}
