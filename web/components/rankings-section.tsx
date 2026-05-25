"use client";

import Link from "next/link";
import { useState } from "react";
import { Star, Search, X } from "lucide-react";
import { RankedItem, RetailStockRow } from "@/lib/api";
import { StarButton } from "@/components/star-button";
import { toProductId } from "@/lib/utils";
import { getSetSymbolUrl } from "@/lib/product-images";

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
    <div className="flex items-center gap-2 mt-1.5">
      <div className="score-bar-track flex-1">
        <div className="score-bar-fill" style={{ width: `${pct}%` }} />
      </div>
      <span
        style={{ color: "var(--muted-foreground)" }}
        className="text-[10px] tabular-nums w-6 text-right"
      >
        {pct}
      </span>
    </div>
  );
}

function RankCard({
  item,
  retailRows,
  isWatched,
}: {
  item: RankedItem;
  retailRows: RetailStockRow[];
  isWatched: boolean;
}) {
  const inStock = retailRows.filter((r) => r.in_stock && r.url);
  const gap = item.retail_gap_pct;
  const href = `/product/${encodeURIComponent(item.product_name)}`;

  const symbolUrl = getSetSymbolUrl(item.product_name);

  return (
    <div className="glass px-4 py-3 relative">
      <Link href={href} className="absolute inset-0 z-0 rounded-[1rem]" aria-label={item.product_name} />
      <div className="flex items-start gap-2">
        <span
          style={{ color: "var(--muted-foreground)" }}
          className="text-sm font-mono mt-0.5 w-5 shrink-0 text-right"
        >
          {item.rank}
        </span>
        {symbolUrl && (
          <div
            className="mt-0.5 shrink-0 w-7 h-7 rounded-md flex items-center justify-center"
            style={{ background: "rgba(124,58,237,0.15)" }}
          >
            <img src={symbolUrl} alt="" width={18} height={18} className="object-contain" />
          </div>
        )}
        <div className="flex-1 min-w-0">
          <div className="flex items-start justify-between gap-2">
            <p className="text-sm font-semibold leading-tight line-clamp-2 flex-1">
              {item.product_name}
            </p>
            <p className="text-sm font-bold shrink-0 tabular-nums">
              {fmt(item.avg_price_nzd)}
            </p>
          </div>
          <ScoreBar score={item.score} />
          <div className="flex items-center justify-between mt-2">
            <div
              style={{ color: "var(--muted-foreground)" }}
              className="flex items-center gap-3 text-[11px]"
            >
              {item.ebay_listings > 0 && <span>{item.ebay_listings} eBay</span>}
              {inStock.length > 0 && gap !== 0 && (
                <span style={{ color: gap > 0 ? "var(--green)" : "var(--red)" }}>
                  {gap > 0 ? "+" : ""}{gap.toFixed(1)}%
                </span>
              )}
            </div>
            <div className="flex items-center gap-1">
              {inStock.length > 0 && (
                <div className="relative z-10 flex gap-1 flex-wrap justify-end">
                  {inStock.slice(0, 2).map((r) => (
                    <a
                      key={r.site}
                      href={r.url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="text-[10px] font-medium px-1.5 py-0.5 rounded-md"
                      style={{ background: "rgba(16,185,129,0.15)", color: "var(--green)" }}
                    >
                      {r.site}
                    </a>
                  ))}
                </div>
              )}
              <StarButton productName={item.product_name} isWatched={isWatched} />
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

interface Props {
  rankings: RankedItem[];
  retailByProduct: Record<string, RetailStockRow[]>;
  watchedIds: string[];
}

export function RankingsSection({ rankings, retailByProduct, watchedIds }: Props) {
  const [filter, setFilter] = useState<"all" | "starred">("all");
  const [query, setQuery] = useState("");
  const watchedSet = new Set(watchedIds);

  const q = query.trim().toLowerCase();
  const displayed = rankings
    .filter((r) => filter === "starred" ? watchedSet.has(toProductId(r.product_name)) : true)
    .filter((r) => q ? r.product_name.toLowerCase().includes(q) : true);

  return (
    <section className="mt-6 px-4 pb-4">
      <div className="flex items-center justify-between mb-3">
        <h2
          style={{ color: "var(--muted-foreground)" }}
          className="text-[10px] uppercase tracking-widest"
        >
          All Rankings
        </h2>
        <button
          onClick={() => setFilter(filter === "starred" ? "all" : "starred")}
          className="flex items-center gap-1.5 text-[10px] font-medium px-2.5 py-1 rounded-full transition-colors"
          style={
            filter === "starred"
              ? { background: "rgba(245,158,11,0.2)", color: "#f59e0b" }
              : { background: "rgba(255,255,255,0.06)", color: "var(--muted-foreground)" }
          }
        >
          <Star size={10} fill={filter === "starred" ? "#f59e0b" : "none"} />
          Starred
        </button>
      </div>

      <div
        className="flex items-center gap-2 rounded-xl px-3 py-2.5 mb-3"
        style={{
          background: "rgba(255,255,255,0.06)",
          border: "1px solid rgba(255,255,255,0.08)",
        }}
      >
        <Search size={15} style={{ color: "var(--muted-foreground)", flexShrink: 0 }} />
        <input
          type="text"
          placeholder="Search rankings…"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          className="flex-1 bg-transparent text-base outline-none placeholder:text-[var(--muted-foreground)]"
        />
        {query && (
          <button onClick={() => setQuery("")} style={{ color: "var(--muted-foreground)" }}>
            <X size={14} />
          </button>
        )}
      </div>

      <div className="flex flex-col gap-2">
        {displayed.map((item) => (
          <RankCard
            key={item.product_name}
            item={item}
            retailRows={retailByProduct[item.product_name] ?? []}
            isWatched={watchedSet.has(toProductId(item.product_name))}
          />
        ))}
        {displayed.length === 0 && q && (
          <p
            className="text-sm text-center py-10"
            style={{ color: "var(--muted-foreground)" }}
          >
            No products match &ldquo;{query}&rdquo;
          </p>
        )}
        {displayed.length === 0 && !q && filter === "starred" && (
          <p
            className="text-sm text-center py-10"
            style={{ color: "var(--muted-foreground)" }}
          >
            No starred items — tap the ★ on any card to watch it.
          </p>
        )}
        {displayed.length === 0 && !q && filter === "all" && (
          <p
            className="text-sm text-center py-10"
            style={{ color: "var(--muted-foreground)" }}
          >
            No rankings yet — run <code>pokemon-tracker sync</code> to populate.
          </p>
        )}
      </div>
    </section>
  );
}
