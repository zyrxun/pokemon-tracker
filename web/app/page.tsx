import { getRankings, getAlerts, getRetail, getWatchlist, RankedItem, AlertRow, RetailStockRow } from "@/lib/api";
import { RankingsSection } from "@/components/rankings-section";
import { LastSynced } from "@/components/last-synced";
import { toProductId } from "@/lib/utils";
import { getSetLogoUrl } from "@/lib/product-images";

function fmt(n: number) {
  return new Intl.NumberFormat("en-NZ", {
    style: "currency",
    currency: "NZD",
    maximumFractionDigits: 0,
  }).format(n);
}

function StatCard({ label, value, sub }: { label: string; value: string; sub?: string }) {
  return (
    <div className="glass p-4">
      <p style={{ color: "var(--muted-foreground)" }} className="text-[10px] uppercase tracking-widest mb-1">
        {label}
      </p>
      <p className="text-xl font-bold leading-none">{value}</p>
      {sub && (
        <p style={{ color: "var(--muted-foreground)" }} className="text-[10px] mt-1">{sub}</p>
      )}
    </div>
  );
}

function MoverCard({ item }: { item: RankedItem }) {
  const pct = Math.round(item.score * 100);
  const logoUrl = getSetLogoUrl(item.product_name);

  return (
    <div className="glass flex-shrink-0 w-40 overflow-hidden">
      {/* Image area */}
      <div
        className="relative h-20 flex items-center justify-center"
        style={{ background: "rgba(124,58,237,0.08)" }}
      >
        {logoUrl && (
          <img src={logoUrl} alt="" className="w-full h-full object-contain p-2" />
        )}
        <span
          className="absolute top-1.5 left-1.5 text-[11px] font-black px-1.5 py-0.5 rounded-full"
          style={{ background: "rgba(7,7,26,0.8)", color: "var(--foreground)" }}
        >
          #{item.rank}
        </span>
        <span
          className="absolute top-1.5 right-1.5 text-[10px] font-bold px-1.5 py-0.5 rounded-full"
          style={{ background: "rgba(16,185,129,0.2)", color: "var(--green)" }}
        >
          {pct}
        </span>
      </div>
      {/* Text area */}
      <div className="p-2.5">
        <p className="text-[11px] font-medium leading-snug line-clamp-2 mb-1.5">
          {item.product_name}
        </p>
        <p className="text-xs font-bold tabular-nums">{fmt(item.avg_price_nzd)}</p>
      </div>
    </div>
  );
}

async function Dashboard() {
  let rankings: RankedItem[] = [];
  let alerts: AlertRow[] = [];
  let retail: RetailStockRow[] = [];
  let watchedIds: string[] = [];
  let error: string | null = null;

  try {
    const [r, a, rt, w] = await Promise.all([
      getRankings(),
      getAlerts(),
      getRetail(),
      getWatchlist(),
    ]);
    rankings = r;
    alerts = a;
    retail = rt;
    watchedIds = (w ?? []).map((row) => row.product_id);
  } catch (e) {
    error = e instanceof Error ? e.message : "Failed to load data";
  }

  if (error) {
    return (
      <div className="glass mx-4 mt-8 px-4 py-3 text-sm" style={{ color: "var(--red)" }}>
        {error} — is <code>pokemon-tracker serve</code> running?
      </div>
    );
  }

  const retailByProduct: Record<string, RetailStockRow[]> = {};
  for (const row of retail) {
    (retailByProduct[row.product_name] ??= []).push(row);
  }

  const avgPrice =
    rankings.length > 0
      ? rankings.reduce((s, r) => s + r.avg_price_nzd, 0) / rankings.length
      : 0;
  const inStockCount = new Set(
    retail.filter((r) => r.in_stock).map((r) => r.product_name)
  ).size;
  const latestSnap = retail
    .map((r) => r.snapped_at)
    .filter(Boolean)
    .sort()
    .at(-1) ?? "";

  return (
    <>
      <header className="relative pt-12 pb-4 px-4">
        <div className="flex items-start justify-between">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">PokéMarket NZ</h1>
            <p style={{ color: "var(--muted-foreground)" }} className="text-xs mt-0.5">
              Sealed TCG box market
            </p>
          </div>
          <div className="mt-1">
            <LastSynced snappedAt={latestSnap} />
          </div>
        </div>
      </header>

      <section className="px-4 grid grid-cols-2 gap-2 sm:grid-cols-4">
        <StatCard label="Products" value={String(rankings.length)} />
        <StatCard label="Avg price" value={fmt(avgPrice)} />
        <StatCard label="In stock" value={String(inStockCount)} sub="retail locations" />
        <StatCard label="Alerts" value={String(alerts.length)} />
      </section>

      {rankings.length > 0 && (
        <section className="mt-6">
          <h2
            style={{ color: "var(--muted-foreground)" }}
            className="text-[10px] uppercase tracking-widest px-4 mb-3"
          >
            Top Movers
          </h2>
          <div className="flex gap-2 overflow-x-auto px-4 pb-1" style={{ scrollbarWidth: "none" }}>
            {rankings.slice(0, 6).map((item) => (
              <MoverCard key={item.product_name} item={item} />
            ))}
          </div>
        </section>
      )}

      <RankingsSection
        rankings={rankings}
        retailByProduct={retailByProduct}
        watchedIds={watchedIds}
      />
    </>
  );
}

export default function Home() {
  return (
    <div className="min-h-dvh relative">
      <div className="hero-glow fixed inset-x-0 top-0 h-72 pointer-events-none" aria-hidden />
      <Dashboard />
    </div>
  );
}
