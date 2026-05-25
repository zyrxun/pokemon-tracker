"use client";

import { useState } from "react";
import { Search, X } from "lucide-react";
import { RetailStockRow } from "@/lib/api";
import { getSetSymbolUrl } from "@/lib/product-images";

function fmt(n: number) {
  return new Intl.NumberFormat("en-NZ", {
    style: "currency",
    currency: "NZD",
    maximumFractionDigits: 0,
  }).format(n);
}

function StockCard({ row }: { row: RetailStockRow }) {
  const symbolUrl = getSetSymbolUrl(row.product_name);
  return (
    <div className="glass px-4 py-3 flex items-center gap-3">
      {symbolUrl && (
        <img src={symbolUrl} alt="" width={24} height={24} className="shrink-0 object-contain" />
      )}
      <div className="flex-1 min-w-0">
        <p className="text-sm font-semibold leading-tight line-clamp-1">{row.product_name}</p>
        <p style={{ color: "var(--muted-foreground)" }} className="text-[11px] mt-0.5">
          {row.site}
          {row.location ? ` · ${row.location}` : ""}
        </p>
      </div>
      <div className="flex items-center gap-3 shrink-0">
        {row.price_nzd > 0 && (
          <span className="text-sm font-bold tabular-nums">{fmt(row.price_nzd)}</span>
        )}
        {row.in_stock && row.url ? (
          <a
            href={row.url}
            target="_blank"
            rel="noopener noreferrer"
            className="text-[10px] font-medium px-2 py-1 rounded-md"
            style={{ background: "rgba(16,185,129,0.15)", color: "var(--green)" }}
          >
            In stock ↗
          </a>
        ) : (
          <span
            className="text-[10px] font-medium px-2 py-1 rounded-md"
            style={{ background: "rgba(239,68,68,0.12)", color: "var(--red)" }}
          >
            Out
          </span>
        )}
      </div>
    </div>
  );
}

export function RetailList({ rows }: { rows: RetailStockRow[] }) {
  const [query, setQuery] = useState("");

  const q = query.trim().toLowerCase();
  const filtered = q
    ? rows.filter((r) => r.product_name.toLowerCase().includes(q))
    : rows;

  const inStock = filtered.filter((r) => r.in_stock);
  const outOfStock = filtered.filter((r) => !r.in_stock);

  return (
    <>
      {/* Search bar */}
      <div className="px-4 mb-4">
        <div
          className="flex items-center gap-2 rounded-xl px-3 py-2.5"
          style={{
            background: "rgba(255,255,255,0.06)",
            border: "1px solid rgba(255,255,255,0.08)",
          }}
        >
          <Search size={15} style={{ color: "var(--muted-foreground)", flexShrink: 0 }} />
          <input
            type="text"
            placeholder="Search products…"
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
      </div>

      {/* Results */}
      {rows.length === 0 ? (
        <p style={{ color: "var(--muted-foreground)" }} className="text-sm text-center py-12 px-4">
          No retail data yet — run <code>pokemon-tracker retail-sync</code>.
        </p>
      ) : filtered.length === 0 ? (
        <p style={{ color: "var(--muted-foreground)" }} className="text-sm text-center py-12 px-4">
          No products match &ldquo;{query}&rdquo;
        </p>
      ) : (
        <>
          {inStock.length > 0 && (
            <section className="px-4 mb-4">
              <h2
                style={{ color: "var(--muted-foreground)" }}
                className="text-[10px] uppercase tracking-widest mb-3"
              >
                In Stock ({inStock.length})
              </h2>
              <div className="flex flex-col gap-2">
                {inStock.map((r, i) => <StockCard key={i} row={r} />)}
              </div>
            </section>
          )}
          {outOfStock.length > 0 && (
            <section className="px-4 pb-4">
              <h2
                style={{ color: "var(--muted-foreground)" }}
                className="text-[10px] uppercase tracking-widest mb-3"
              >
                Out of Stock ({outOfStock.length})
              </h2>
              <div className="flex flex-col gap-2">
                {outOfStock.map((r, i) => <StockCard key={i} row={r} />)}
              </div>
            </section>
          )}
        </>
      )}
    </>
  );
}
