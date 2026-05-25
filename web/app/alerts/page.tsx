import { getAlerts, AlertRow } from "@/lib/api";

function alertColor(type: string) {
  if (type === "price_drop") return "var(--green)";
  if (type === "restock") return "#a855f7";
  return "var(--muted-foreground)";
}

function AlertCard({ alert }: { alert: AlertRow }) {
  const color = alertColor(alert.AlertType);
  const date = new Date(alert.SentAt);
  const relTime = !isNaN(date.getTime())
    ? date.toLocaleString("en-NZ", { dateStyle: "short", timeStyle: "short" })
    : "";

  return (
    <div className="glass px-4 py-3">
      <div className="flex items-start justify-between gap-2 mb-1">
        <span
          className="text-[10px] font-semibold uppercase tracking-wide px-1.5 py-0.5 rounded"
          style={{ background: `color-mix(in srgb, ${color} 15%, transparent)`, color }}
        >
          {alert.AlertType.replace("_", " ")}
        </span>
        {relTime && (
          <span style={{ color: "var(--muted-foreground)" }} className="text-[10px]">
            {relTime}
          </span>
        )}
      </div>
      <p className="text-sm font-medium leading-tight">{alert.ProductID}</p>
      <p style={{ color: "var(--muted-foreground)" }} className="text-xs mt-1 leading-snug">
        {alert.Message}
      </p>
    </div>
  );
}

async function AlertsData() {
  let alerts: AlertRow[] = [];
  let error: string | null = null;

  try {
    alerts = await getAlerts();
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

  return (
    <section className="mt-6 px-4 pb-4">
      <h2
        style={{ color: "var(--muted-foreground)" }}
        className="text-[10px] uppercase tracking-widest mb-3"
      >
        Recent Alerts ({alerts.length})
      </h2>
      <div className="flex flex-col gap-2">
        {alerts.map((a, i) => <AlertCard key={i} alert={a} />)}
        {alerts.length === 0 && (
          <p
            style={{ color: "var(--muted-foreground)" }}
            className="text-sm text-center py-12"
          >
            No alerts yet — run <code>pokemon-tracker alert</code>.
          </p>
        )}
      </div>
    </section>
  );
}

export default function AlertsPage() {
  return (
    <div className="min-h-dvh relative">
      <div className="hero-glow fixed inset-x-0 top-0 h-72 pointer-events-none" aria-hidden />
      <header className="relative pt-12 pb-4 px-4">
        <h1 className="text-2xl font-bold tracking-tight">Alerts</h1>
        <p style={{ color: "var(--muted-foreground)" }} className="text-xs mt-0.5">
          Price drops &amp; restocks
        </p>
      </header>
      <AlertsData />
    </div>
  );
}
