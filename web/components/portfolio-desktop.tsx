"use client";

import React, { useState, useMemo, useTransition } from "react";
import {
  AreaChart,
  Area,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
} from "recharts";
import { Plus, TrendingUp, TrendingDown, Pencil, Trash2, Eye, EyeOff } from "lucide-react";
import { PortfolioCard } from "@/lib/api";
import { updatePortfolioCard, deletePortfolioCard } from "@/lib/actions";
import { AddSheet } from "@/components/portfolio-client";
import { getSetSymbolUrl } from "@/lib/product-images";

type TimeRangeKey = "1D" | "7D" | "1M" | "3M" | "6M" | "MAX";

interface ChartDataPoint {
  timestamp: number;
  value: number;
  label: string;
}

type SnapshotRow = { value_nzd: number; card_count: number; snapped_at: string };

function filterHistoryForRange(history: SnapshotRow[], range: TimeRangeKey): ChartDataPoint[] {
  const days = DAYS_MAP[range];
  const cutoff = Date.now() - days * 24 * 60 * 60 * 1000;
  return history
    .filter((p) => new Date(p.snapped_at).getTime() >= cutoff)
    .map((p) => {
      const date = new Date(p.snapped_at);
      const label =
        days === 1
          ? date.toLocaleTimeString("en-NZ", { hour: "2-digit", minute: "2-digit" })
          : date.toLocaleDateString("en-NZ", { month: "short", day: "numeric" });
      return { timestamp: date.getTime(), value: p.value_nzd, label };
    });
}

function fmt(value: number): string {
  return new Intl.NumberFormat("en-NZ", {
    style: "currency",
    currency: "NZD",
    maximumFractionDigits: 0,
  }).format(value);
}

const CONDITIONS = ["NM", "LP", "MP", "HP", "DMG"];

function HoldingCard({ card, marketPrice }: { card: PortfolioCard; marketPrice: number }) {
  const [editing, setEditing] = useState(false);
  const [editQty, setEditQty] = useState(String(card.quantity));
  const [editCond, setEditCond] = useState(card.condition);
  const [pending, startTransition] = useTransition();
  const [delPending, startDel] = useTransition();

  const cost = card.purchase_price_nzd * card.quantity;
  const hasMarket = marketPrice > 0;
  const marketValue = marketPrice * card.quantity;
  const pl = hasMarket ? marketValue - cost : 0;
  const plPct = cost > 0 && hasMarket ? (pl / cost) * 100 : null;
  const symbolUrl = getSetSymbolUrl(card.card_name);

  function save() {
    const qty = parseInt(editQty, 10);
    if (isNaN(qty) || qty < 1) return;
    startTransition(async () => {
      await updatePortfolioCard(card.id, qty, editCond);
      setEditing(false);
    });
  }

  function remove() {
    startDel(async () => {
      await deletePortfolioCard(card.id);
    });
  }

  return (
    <div
      style={{
        background: "rgba(255,255,255,0.04)",
        border: "1px solid rgba(255,255,255,0.08)",
        borderRadius: 10,
        padding: 16,
        backdropFilter: "blur(10px)",
        opacity: delPending ? 0.4 : 1,
        transition: "all 0.25s cubic-bezier(0.23, 1, 0.32, 1)",
        position: "relative",
        overflow: "hidden",
      }}
      onMouseEnter={(e) => {
        e.currentTarget.style.borderColor = "rgba(139,92,246,0.3)";
        e.currentTarget.style.transform = "translateY(-2px)";
      }}
      onMouseLeave={(e) => {
        e.currentTarget.style.borderColor = "rgba(255,255,255,0.08)";
        e.currentTarget.style.transform = "translateY(0)";
      }}
    >
      <div style={{
        position: "absolute", top: 0, left: 0, right: 0, height: 3,
        background: "linear-gradient(135deg, #a855f7 0%, #7c3aed 100%)", opacity: 0.6,
      }} />
      <div style={{ display: "flex", alignItems: "flex-start", gap: 10, marginBottom: 8 }}>
        {symbolUrl && (
          <img src={symbolUrl} alt="" width={24} height={24}
            style={{ flexShrink: 0, objectFit: "contain", marginTop: 1 }} />
        )}
        <p style={{
          fontSize: 14, fontWeight: 600, color: "rgba(255,255,255,0.95)",
          margin: 0, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", flex: 1,
        }}>
          {card.card_name}
        </p>
      </div>

      {editing ? (
        <div style={{ display: "flex", gap: 8, alignItems: "center", marginBottom: 10 }}>
          <input
            type="number" value={editQty} min={1}
            onChange={(e) => setEditQty(e.target.value)}
            style={{
              width: 60, borderRadius: 6, padding: "4px 8px", fontSize: 13,
              background: "rgba(255,255,255,0.08)", border: "1px solid rgba(255,255,255,0.12)",
              color: "rgba(255,255,255,0.95)", outline: "none",
            }}
          />
          <select
            value={editCond} onChange={(e) => setEditCond(e.target.value)}
            style={{
              borderRadius: 6, padding: "4px 8px", fontSize: 13,
              background: "rgba(255,255,255,0.08)", border: "1px solid rgba(255,255,255,0.12)",
              color: "rgba(255,255,255,0.95)", outline: "none",
            }}
          >
            {CONDITIONS.map((c) => <option key={c} value={c} style={{ background: "#0c0c20" }}>{c}</option>)}
          </select>
          <button onClick={save} disabled={pending}
            style={{ fontSize: 12, color: "#10b981", cursor: "pointer", background: "none", border: "none" }}>
            Save
          </button>
          <button onClick={() => setEditing(false)}
            style={{ fontSize: 12, color: "rgba(255,255,255,0.4)", cursor: "pointer", background: "none", border: "none" }}>
            Cancel
          </button>
        </div>
      ) : (
        <div style={{ display: "flex", gap: 8, marginBottom: 10 }}>
          <span style={{
            fontSize: 11, padding: "3px 8px", borderRadius: 4,
            background: "rgba(255,255,255,0.08)", color: "rgba(255,255,255,0.6)",
          }}>
            {card.condition}
          </span>
          <span style={{ fontSize: 11, color: "rgba(255,255,255,0.5)" }}>×{card.quantity}</span>
        </div>
      )}

      {hasMarket ? (
        <>
          <p style={{ fontSize: 18, fontWeight: 700, color: "rgba(255,255,255,0.95)", margin: "0 0 4px", fontVariantNumeric: "tabular-nums" }}>
            {fmt(marketValue)}
          </p>
          {plPct !== null && (
            <p style={{ fontSize: 12, fontWeight: 600, color: pl >= 0 ? "#10b981" : "#ef4444", margin: 0, fontVariantNumeric: "tabular-nums" }}>
              {pl >= 0 ? "+" : ""}{fmt(pl)} ({plPct >= 0 ? "+" : ""}{plPct.toFixed(1)}%)
            </p>
          )}
        </>
      ) : (
        <p style={{ fontSize: 14, color: "rgba(255,255,255,0.5)", margin: 0 }}>
          {cost > 0 ? fmt(cost) : "—"}
        </p>
      )}

      <p style={{ fontSize: 11, color: "rgba(255,255,255,0.4)", margin: "6px 0 0" }}>
        Paid {fmt(cost)}
      </p>

      {!editing && (
        <div style={{ display: "flex", gap: 6, marginTop: 10 }}>
          <button onClick={() => setEditing(true)}
            style={{
              display: "flex", alignItems: "center", gap: 4, fontSize: 11, padding: "4px 8px",
              borderRadius: 5, background: "rgba(255,255,255,0.06)", color: "rgba(255,255,255,0.5)",
              border: "none", cursor: "pointer",
            }}>
            <Pencil size={10} /> Edit
          </button>
          <button onClick={remove} disabled={delPending}
            style={{
              display: "flex", alignItems: "center", gap: 4, fontSize: 11, padding: "4px 8px",
              borderRadius: 5, background: "rgba(239,68,68,0.08)", color: "#ef4444",
              border: "none", cursor: "pointer",
            }}>
            <Trash2 size={10} /> Remove
          </button>
        </div>
      )}
    </div>
  );
}

function MetricCard({ label, value }: { label: string; value: string | number }) {
  return (
    <div style={{
      background: "rgba(255,255,255,0.06)", border: "1px solid rgba(255,255,255,0.08)",
      borderRadius: 10, padding: "14px 12px", flex: 1,
    }}>
      <p style={{ fontSize: 10, textTransform: "uppercase", letterSpacing: 1, color: "rgba(255,255,255,0.4)", margin: "0 0 6px" }}>
        {label}
      </p>
      <p style={{ fontSize: 18, fontWeight: 700, color: "rgba(255,255,255,0.95)", margin: 0, fontVariantNumeric: "tabular-nums" }}>
        {value}
      </p>
    </div>
  );
}

const TIME_RANGES: { label: string; key: TimeRangeKey }[] = [
  { label: "1D", key: "1D" },
  { label: "7D", key: "7D" },
  { label: "1M", key: "1M" },
  { label: "3M", key: "3M" },
  { label: "6M", key: "6M" },
  { label: "MAX", key: "MAX" },
];

const DAYS_MAP: Record<TimeRangeKey, number> = {
  "1D": 1, "7D": 7, "1M": 30, "3M": 90, "6M": 180, MAX: 365,
};

export function PortfolioDesktop({
  cards,
  marketPrices,
  history,
}: {
  cards: PortfolioCard[];
  marketPrices: Record<string, number>;
  history: SnapshotRow[];
}) {
  const [selectedRange, setSelectedRange] = useState<TimeRangeKey>("1M");
  const [showAdd, setShowAdd] = useState(false);
  const [showValue, setShowValue] = useState(true);

  const metrics = useMemo(() => {
    let totalMarketValue = 0;
    let totalCost = 0;
    for (const card of cards) {
      const mp = marketPrices[card.card_name.toLowerCase().trim()] ?? 0;
      totalMarketValue += mp * card.quantity;
      totalCost += card.purchase_price_nzd * card.quantity;
    }
    const hasMarket = totalMarketValue > 0;
    const displayValue = hasMarket ? totalMarketValue : totalCost;
    const pl = hasMarket ? totalMarketValue - totalCost : 0;
    const plPct = totalCost > 0 && hasMarket ? (pl / totalCost) * 100 : null;
    return {
      totalMarketValue, totalCost, displayValue, pl, plPct,
      cardCount: cards.length,
      quantityTotal: cards.reduce((s, c) => s + c.quantity, 0),
    };
  }, [cards, marketPrices]);

  const chartData = useMemo(
    () => filterHistoryForRange(history, selectedRange),
    [history, selectedRange]
  );

  const isPositive = metrics.pl >= 0;

  return (
    <div className="min-h-screen" style={{ background: "#0c0c20" }}>
      <div style={{ padding: "32px 40px", maxWidth: 1400, margin: "0 auto" }}>

        {/* Header */}
        <div style={{ marginBottom: 40 }}>
          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start", marginBottom: 20, flexWrap: "wrap", gap: 16 }}>
            <div>
              <p style={{ fontSize: 11, textTransform: "uppercase", letterSpacing: 1.5, color: "rgba(255,255,255,0.4)", marginBottom: 12 }}>
                Portfolio Value
              </p>
              {showValue ? (
                <p style={{
                  fontSize: 52, fontWeight: 700, margin: "0 0 12px",
                  fontVariantNumeric: "tabular-nums", letterSpacing: -0.5,
                  background: "linear-gradient(135deg, #a855f7 0%, #7c3aed 100%)",
                  WebkitBackgroundClip: "text", WebkitTextFillColor: "transparent", backgroundClip: "text",
                }}>
                  {fmt(metrics.displayValue)}
                </p>
              ) : (
                <p style={{ fontSize: 52, fontWeight: 700, margin: "0 0 12px", color: "rgba(255,255,255,0.3)" }}>
                  ••••••
                </p>
              )}
              {metrics.plPct !== null && showValue && (
                <div style={{ display: "flex", alignItems: "center", gap: 10, flexWrap: "wrap" }}>
                  <div style={{
                    display: "flex", alignItems: "center", gap: 8, padding: "8px 12px", borderRadius: 8,
                    background: isPositive ? "rgba(16,185,129,0.12)" : "rgba(239,68,68,0.10)",
                    border: `1px solid ${isPositive ? "#10b981" : "#ef4444"}`,
                  }}>
                    {isPositive ? <TrendingUp size={16} color="#10b981" /> : <TrendingDown size={16} color="#ef4444" />}
                    <span style={{ fontSize: 14, fontWeight: 700, color: isPositive ? "#10b981" : "#ef4444", fontVariantNumeric: "tabular-nums" }}>
                      {isPositive ? "+" : ""}{fmt(metrics.pl)}
                    </span>
                  </div>
                  <span style={{ fontSize: 14, fontWeight: 700, color: isPositive ? "#10b981" : "#ef4444", fontVariantNumeric: "tabular-nums" }}>
                    ({isPositive ? "+" : ""}{metrics.plPct.toFixed(1)}%)
                  </span>
                  <span style={{ fontSize: 12, color: "rgba(255,255,255,0.4)" }}>
                    vs cost {fmt(metrics.totalCost)}
                  </span>
                </div>
              )}
            </div>
            <button
              onClick={() => setShowValue(!showValue)}
              style={{
                display: "flex", alignItems: "center", gap: 8,
                padding: "8px 16px", borderRadius: 8, fontSize: 13, cursor: "pointer",
                background: "transparent", color: "rgba(255,255,255,0.4)",
                border: "1px solid rgba(139,92,246,0.3)", transition: "all 0.2s",
              }}
              onMouseEnter={(e) => { e.currentTarget.style.borderColor = "rgba(139,92,246,0.6)"; e.currentTarget.style.color = "rgba(255,255,255,0.7)"; }}
              onMouseLeave={(e) => { e.currentTarget.style.borderColor = "rgba(139,92,246,0.3)"; e.currentTarget.style.color = "rgba(255,255,255,0.4)"; }}
            >
              {showValue ? <Eye size={16} /> : <EyeOff size={16} />}
              {showValue ? "Hide" : "Show"} Value
            </button>
          </div>
          <div style={{ display: "flex", gap: 12 }}>
            <MetricCard label="Products" value={metrics.cardCount} />
            <MetricCard label="Total Qty" value={metrics.quantityTotal} />
            <MetricCard label="Total Cost" value={fmt(metrics.totalCost)} />
          </div>
        </div>

        {/* Chart */}
        <div style={{
          background: "rgba(255,255,255,0.04)", border: "1px solid rgba(255,255,255,0.08)",
          borderRadius: 12, padding: 24, marginBottom: 32, backdropFilter: "blur(10px)",
        }}>
          <div style={{ display: "flex", gap: 8, marginBottom: 20 }}>
            {TIME_RANGES.map((r) => (
              <button key={r.key} onClick={() => setSelectedRange(r.key)}
                style={{
                  padding: "6px 12px", borderRadius: 8, fontSize: 12, fontWeight: 600, cursor: "pointer", transition: "all 0.2s",
                  border: selectedRange === r.key ? "1px solid rgba(124,58,237,0.5)" : "1px solid rgba(255,255,255,0.1)",
                  background: selectedRange === r.key ? "rgba(124,58,237,0.15)" : "transparent",
                  color: selectedRange === r.key ? "rgba(168,85,247,1)" : "rgba(255,255,255,0.5)",
                }}>
                {r.label}
              </button>
            ))}
          </div>
          {chartData.length >= 2 ? (
            <div style={{ height: 260 }}>
              <ResponsiveContainer width="100%" height="100%">
                <AreaChart data={chartData} margin={{ top: 10, right: 30, left: 0, bottom: 0 }}>
                  <defs>
                    <linearGradient id="colorValue" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="5%" stopColor="rgba(168,85,247,0.6)" stopOpacity={0.8} />
                      <stop offset="95%" stopColor="rgba(168,85,247,0.1)" stopOpacity={0} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid strokeDasharray="4 4" stroke="rgba(139,92,246,0.1)" vertical={false} />
                  <XAxis dataKey="label" stroke="rgba(255,255,255,0.3)" style={{ fontSize: 11 }} axisLine={false} tickLine={false} />
                  <YAxis stroke="rgba(255,255,255,0.3)" style={{ fontSize: 11 }} axisLine={false} tickLine={false}
                    tickFormatter={(v) => `$${(v / 1000).toFixed(0)}k`} />
                  <Tooltip
                    contentStyle={{ background: "rgba(12,12,32,0.95)", border: "1px solid rgba(255,255,255,0.1)", borderRadius: 8, fontSize: 12 }}
                    formatter={(value) => [fmt(Number(value) || 0), "Value"]}
                    labelStyle={{ color: "rgba(255,255,255,0.7)" }}
                  />
                  <Area type="monotone" dataKey="value" stroke="rgba(168,85,247,1)" strokeWidth={2.5}
                    fillOpacity={1} fill="url(#colorValue)" isAnimationActive />
                </AreaChart>
              </ResponsiveContainer>
            </div>
          ) : (
            <div style={{ height: 260, display: "flex", alignItems: "center", justifyContent: "center" }}>
              <p style={{ fontSize: 13, color: "rgba(255,255,255,0.3)", textAlign: "center" }}>
                No history for this range yet — snapshots accumulate automatically each sync
              </p>
            </div>
          )}
        </div>

        {/* Holdings grid */}
        <div>
          <p style={{ fontSize: 11, textTransform: "uppercase", letterSpacing: 1.5, color: "rgba(255,255,255,0.4)", marginBottom: 16 }}>
            Holdings
          </p>
          {cards.length === 0 ? (
            <p style={{ textAlign: "center", padding: "48px 24px", color: "rgba(255,255,255,0.4)", fontSize: 14 }}>
              No cards yet — click + to add your first entry
            </p>
          ) : (
            <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fill, minmax(300px, 1fr))", gap: 16 }}>
              {cards.map((card) => (
                <HoldingCard
                  key={card.id}
                  card={card}
                  marketPrice={marketPrices[card.card_name.toLowerCase().trim()] ?? 0}
                />
              ))}
            </div>
          )}
        </div>
      </div>

      {/* FAB */}
      <button
        onClick={() => setShowAdd(true)}
        style={{
          position: "fixed", bottom: 32, right: 32,
          width: 56, height: 56, borderRadius: "50%",
          background: "var(--accent)", color: "#fff", border: "none", cursor: "pointer",
          display: "flex", alignItems: "center", justifyContent: "center",
          boxShadow: "0 8px 16px rgba(124,58,237,0.3)", transition: "transform 0.2s, box-shadow 0.2s",
        }}
        onMouseEnter={(e) => {
          e.currentTarget.style.transform = "scale(1.05)";
          e.currentTarget.style.boxShadow = "0 12px 24px rgba(124,58,237,0.4)";
        }}
        onMouseLeave={(e) => {
          e.currentTarget.style.transform = "scale(1)";
          e.currentTarget.style.boxShadow = "0 8px 16px rgba(124,58,237,0.3)";
        }}
        aria-label="Add to portfolio"
      >
        <Plus size={24} />
      </button>

      {showAdd && <AddSheet onClose={() => setShowAdd(false)} />}
    </div>
  );
}
