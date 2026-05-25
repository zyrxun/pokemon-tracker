"use client";

import { useState, useTransition, useRef } from "react";
import { Plus, Trash2, Pencil, X, Check } from "lucide-react";
import { PortfolioCard } from "@/lib/api";
import { addPortfolioCard, updatePortfolioCard, deletePortfolioCard } from "@/lib/actions";
import { getSetSymbolUrl } from "@/lib/product-images";

function fmt(n: number) {
  return new Intl.NumberFormat("en-NZ", {
    style: "currency",
    currency: "NZD",
    maximumFractionDigits: 0,
  }).format(n);
}

const CONDITIONS = ["NM", "LP", "MP", "HP", "DMG"];

// ── Add card sheet ────────────────────────────────────────────────────────────
export function AddSheet({ onClose }: { onClose: () => void }) {
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState("");
  const nameRef = useRef<HTMLInputElement>(null);
  const qtyRef = useRef<HTMLInputElement>(null);
  const priceRef = useRef<HTMLInputElement>(null);
  const condRef = useRef<HTMLSelectElement>(null);

  function submit(e: React.FormEvent) {
    e.preventDefault();
    const name = nameRef.current?.value.trim() ?? "";
    const qty = parseInt(qtyRef.current?.value ?? "1", 10);
    const price = parseFloat(priceRef.current?.value ?? "0");
    const cond = condRef.current?.value ?? "NM";

    if (!name) { setError("Product name is required"); return; }
    if (isNaN(qty) || qty < 1) { setError("Quantity must be at least 1"); return; }

    setError("");
    startTransition(async () => {
      try {
        await addPortfolioCard({ card_name: name, quantity: qty, purchase_price_nzd: price, condition: cond });
        onClose();
      } catch (err) {
        setError(err instanceof Error ? err.message : "Failed to add");
      }
    });
  }

  return (
    <>
      {/* Backdrop */}
      <div
        className="fixed inset-0 z-40 bg-black/60 backdrop-blur-sm"
        onClick={onClose}
      />
      {/* Sheet */}
      <div
        className="fixed inset-x-0 bottom-0 z-50 rounded-t-2xl p-6 pb-10"
        style={{ background: "rgba(12,12,32,0.98)", border: "1px solid rgba(255,255,255,0.08)" }}
      >
        <div className="flex items-center justify-between mb-5">
          <h2 className="text-base font-bold">Add to Portfolio</h2>
          <button onClick={onClose} style={{ color: "var(--muted-foreground)" }}>
            <X size={20} />
          </button>
        </div>

        <form onSubmit={submit} className="flex flex-col gap-3">
          <div>
            <label className="text-[10px] uppercase tracking-widest mb-1.5 block"
              style={{ color: "var(--muted-foreground)" }}>
              Product name
            </label>
            <input
              ref={nameRef}
              type="text"
              placeholder="e.g. Prismatic Evolutions ETB"
              className="w-full rounded-lg px-3 py-2.5 text-sm outline-none"
              style={{
                background: "rgba(255,255,255,0.06)",
                border: "1px solid rgba(255,255,255,0.1)",
                color: "var(--foreground)",
              }}
            />
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="text-[10px] uppercase tracking-widest mb-1.5 block"
                style={{ color: "var(--muted-foreground)" }}>
                Qty
              </label>
              <input
                ref={qtyRef}
                type="number"
                defaultValue={1}
                min={1}
                className="w-full rounded-lg px-3 py-2.5 text-sm outline-none"
                style={{
                  background: "rgba(255,255,255,0.06)",
                  border: "1px solid rgba(255,255,255,0.1)",
                  color: "var(--foreground)",
                }}
              />
            </div>
            <div>
              <label className="text-[10px] uppercase tracking-widest mb-1.5 block"
                style={{ color: "var(--muted-foreground)" }}>
                Paid (NZD)
              </label>
              <input
                ref={priceRef}
                type="number"
                defaultValue={0}
                min={0}
                step={0.01}
                className="w-full rounded-lg px-3 py-2.5 text-sm outline-none"
                style={{
                  background: "rgba(255,255,255,0.06)",
                  border: "1px solid rgba(255,255,255,0.1)",
                  color: "var(--foreground)",
                }}
              />
            </div>
          </div>

          <div>
            <label className="text-[10px] uppercase tracking-widest mb-1.5 block"
              style={{ color: "var(--muted-foreground)" }}>
              Condition
            </label>
            <select
              ref={condRef}
              defaultValue="NM"
              className="w-full rounded-lg px-3 py-2.5 text-sm outline-none"
              style={{
                background: "rgba(255,255,255,0.06)",
                border: "1px solid rgba(255,255,255,0.1)",
                color: "var(--foreground)",
              }}
            >
              {CONDITIONS.map((c) => (
                <option key={c} value={c} style={{ background: "#0c0c20" }}>{c}</option>
              ))}
            </select>
          </div>

          {error && (
            <p className="text-xs" style={{ color: "var(--red)" }}>{error}</p>
          )}

          <button
            type="submit"
            disabled={pending}
            className="mt-1 rounded-xl py-3 text-sm font-semibold transition-opacity disabled:opacity-50"
            style={{ background: "var(--accent)", color: "#fff" }}
          >
            {pending ? "Adding…" : "Add to Portfolio"}
          </button>
        </form>
      </div>
    </>
  );
}

// ── Inline edit row ───────────────────────────────────────────────────────────
function EditRow({
  card,
  onCancel,
}: {
  card: PortfolioCard;
  onCancel: () => void;
}) {
  const [pending, startTransition] = useTransition();
  const qtyRef = useRef<HTMLInputElement>(null);
  const condRef = useRef<HTMLSelectElement>(null);

  function save() {
    const qty = parseInt(qtyRef.current?.value ?? String(card.quantity), 10);
    const cond = condRef.current?.value ?? card.condition;
    startTransition(async () => {
      await updatePortfolioCard(card.id, qty, cond);
      onCancel();
    });
  }

  return (
    <div className="flex items-center gap-2 py-2">
      <input
        ref={qtyRef}
        type="number"
        defaultValue={card.quantity}
        min={1}
        className="w-16 rounded-lg px-2 py-1.5 text-sm outline-none"
        style={{
          background: "rgba(255,255,255,0.08)",
          border: "1px solid rgba(255,255,255,0.12)",
          color: "var(--foreground)",
        }}
      />
      <select
        ref={condRef}
        defaultValue={card.condition}
        className="rounded-lg px-2 py-1.5 text-sm outline-none"
        style={{
          background: "rgba(255,255,255,0.08)",
          border: "1px solid rgba(255,255,255,0.12)",
          color: "var(--foreground)",
        }}
      >
        {CONDITIONS.map((c) => (
          <option key={c} value={c} style={{ background: "#0c0c20" }}>{c}</option>
        ))}
      </select>
      <button
        onClick={save}
        disabled={pending}
        className="rounded-lg p-1.5 transition-colors"
        style={{ color: "var(--green)" }}
      >
        <Check size={16} />
      </button>
      <button
        onClick={onCancel}
        className="rounded-lg p-1.5"
        style={{ color: "var(--muted-foreground)" }}
      >
        <X size={16} />
      </button>
    </div>
  );
}

// ── Single card row ───────────────────────────────────────────────────────────
function CardRow({ card, marketPrice }: { card: PortfolioCard; marketPrice: number }) {
  const [editing, setEditing] = useState(false);
  const [delPending, startDel] = useTransition();

  const cost = card.purchase_price_nzd * card.quantity;
  const hasMarket = marketPrice > 0;
  const marketValue = marketPrice * card.quantity;
  const pl = hasMarket ? marketValue - cost : 0;
  const plPct = cost > 0 && hasMarket ? (pl / cost) * 100 : null;
  const symbolUrl = getSetSymbolUrl(card.card_name);

  function remove() {
    startDel(async () => {
      await deletePortfolioCard(card.id);
    });
  }

  return (
    <div
      className="glass px-4 py-3 transition-opacity"
      style={{ opacity: delPending ? 0.4 : 1 }}
    >
      <div className="flex items-start gap-3">
        {/* Set symbol */}
        {symbolUrl && (
          <img
            src={symbolUrl}
            alt=""
            width={28}
            height={28}
            className="mt-0.5 shrink-0 object-contain"
            style={{ filter: "drop-shadow(0 0 4px rgba(124,58,237,0.4))" }}
          />
        )}
        <div className="flex-1 min-w-0">
          <p className="text-sm font-semibold leading-tight line-clamp-1">{card.card_name}</p>
          <div className="flex items-center gap-2 mt-0.5">
            <span
              className="text-[10px] px-1.5 py-0.5 rounded font-medium"
              style={{ background: "rgba(255,255,255,0.08)", color: "var(--muted-foreground)" }}
            >
              {card.condition}
            </span>
            <span style={{ color: "var(--muted-foreground)" }} className="text-[11px]">
              ×{card.quantity}
            </span>
            {cost > 0 && (
              <span style={{ color: "var(--muted-foreground)" }} className="text-[11px]">
                paid {fmt(cost)}
              </span>
            )}
          </div>
        </div>

        <div className="text-right shrink-0">
          {hasMarket ? (
            <>
              <p className="text-sm font-bold tabular-nums">{fmt(marketValue)}</p>
              {plPct !== null && (
                <p
                  className="text-[11px] font-medium tabular-nums"
                  style={{ color: pl >= 0 ? "var(--green)" : "var(--red)" }}
                >
                  {pl >= 0 ? "+" : ""}{fmt(pl)} ({plPct >= 0 ? "+" : ""}{plPct.toFixed(1)}%)
                </p>
              )}
            </>
          ) : (
            <p style={{ color: "var(--muted-foreground)" }} className="text-sm">
              {cost > 0 ? fmt(cost) : "—"}
            </p>
          )}
        </div>
      </div>

      {editing ? (
        <EditRow card={card} onCancel={() => setEditing(false)} />
      ) : (
        <div className="flex items-center gap-2 mt-2">
          <button
            onClick={() => setEditing(true)}
            className="flex items-center gap-1 text-[11px] px-2 py-1 rounded-md transition-colors"
            style={{ color: "var(--muted-foreground)", background: "rgba(255,255,255,0.05)" }}
          >
            <Pencil size={11} /> Edit
          </button>
          <button
            onClick={remove}
            disabled={delPending}
            className="flex items-center gap-1 text-[11px] px-2 py-1 rounded-md transition-colors"
            style={{ color: "var(--red)", background: "rgba(239,68,68,0.08)" }}
          >
            <Trash2 size={11} /> Remove
          </button>
        </div>
      )}
    </div>
  );
}

// ── Public exports ────────────────────────────────────────────────────────────
export function PortfolioList({
  cards,
  marketPrices,
}: {
  cards: PortfolioCard[];
  marketPrices: Record<string, number>;
}) {
  const [showAdd, setShowAdd] = useState(false);

  return (
    <>
      <div className="flex flex-col gap-2">
        {cards.map((c) => (
          <CardRow
            key={c.id}
            card={c}
            marketPrice={marketPrices[c.card_name.toLowerCase().trim()] ?? 0}
          />
        ))}
        {cards.length === 0 && (
          <p
            className="text-sm text-center py-12"
            style={{ color: "var(--muted-foreground)" }}
          >
            No cards yet — tap + to add your first entry.
          </p>
        )}
      </div>

      {/* FAB */}
      <button
        onClick={() => setShowAdd(true)}
        className="fixed bottom-24 right-5 z-30 w-14 h-14 rounded-full shadow-lg flex items-center justify-center transition-transform active:scale-95"
        style={{ background: "var(--accent)", color: "#fff" }}
        aria-label="Add card"
      >
        <Plus size={24} />
      </button>

      {showAdd && <AddSheet onClose={() => setShowAdd(false)} />}
    </>
  );
}
