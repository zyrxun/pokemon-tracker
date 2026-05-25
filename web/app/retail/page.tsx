import { getRetail, RetailStockRow } from "@/lib/api";
import { RetailList } from "@/components/retail-list";

async function RetailData() {
  let rows: RetailStockRow[] = [];
  let error: string | null = null;

  try {
    rows = await getRetail();
  } catch (e) {
    error = e instanceof Error ? e.message : "Failed to load data";
  }

  if (error) {
    return (
      <div className="glass mx-4 mt-8 px-4 py-3 text-sm" style={{ color: "var(--red)" }}>
        {error}
      </div>
    );
  }

  return <RetailList rows={rows} />;
}

export default function RetailPage() {
  return (
    <div className="min-h-dvh relative">
      <div className="hero-glow fixed inset-x-0 top-0 h-72 pointer-events-none" aria-hidden />
      <header className="relative pt-12 pb-4 px-4">
        <h1 className="text-2xl font-bold tracking-tight">Retail Stock</h1>
        <p style={{ color: "var(--muted-foreground)" }} className="text-xs mt-0.5">
          NZ store availability
        </p>
      </header>
      <RetailData />
    </div>
  );
}
