import { getPortfolio, getPortfolioValue, getRankings, PortfolioCard, PortfolioValue } from "@/lib/api";
import { PortfolioDesktop } from "@/components/portfolio-desktop";

async function PortfolioData() {
  let cards: PortfolioCard[] = [];
  let marketPrices: Record<string, number> = {};
  let portfolioValue: PortfolioValue = { total_nzd: 0, card_count: 0, history: [] };
  let error: string | null = null;

  try {
    const [portfolio, pv, rankings] = await Promise.all([
      getPortfolio(),
      getPortfolioValue(365),
      getRankings(),
    ]);
    cards = portfolio ?? [];
    portfolioValue = pv;

    for (const r of rankings) {
      marketPrices[r.product_name.toLowerCase().trim()] = r.avg_price_nzd;
    }
  } catch (e) {
    error = e instanceof Error ? e.message : "Failed to load";
  }

  if (error) {
    return (
      <div className="glass mx-4 mt-8 px-4 py-3 text-sm" style={{ color: "var(--red)" }}>
        {error} — is <code>pokemon-tracker serve</code> running?
      </div>
    );
  }

  return <PortfolioDesktop cards={cards} marketPrices={marketPrices} history={portfolioValue.history ?? []} />;
}

export default function PortfolioPage() {
  return <PortfolioData />;
}
