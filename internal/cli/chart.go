// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"sort"
	"time"

	"pokemon-tracker/internal/store"

	"github.com/spf13/cobra"
)

type chartPoint struct {
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Label   string  `json:"label"`
	Price   float64 `json:"price"`
	Sellers int     `json:"sellers"`
	Rank    int     `json:"rank"`
	Radius  float64 `json:"radius"`
}

type chartBarData struct {
	Labels    []string  `json:"labels"`
	Sentiment []float64 `json:"sentiment"`
	Velocity  []float64 `json:"velocity"`
}

type chartTmplData struct {
	GeneratedAt  string
	ProductCount int
	HotJSON      template.JS
	WarmJSON     template.JS
	NeutralJSON  template.JS
	ColdJSON     template.JS
	BarJSON      template.JS
}

// histWeekPoint is one time-stamped value for the history chart.
type histWeekPoint struct {
	DateStr string  `json:"date"` // "2026-03-17"
	Value   float64 `json:"value"`
}

// histProduct holds weekly sentiment and price series for one product.
type histProduct struct {
	Name      string          `json:"name"`
	Sentiment []histWeekPoint `json:"sentiment"`
	Price     []histWeekPoint `json:"price"`
}

type histTmplData struct {
	GeneratedAt  string
	ProductsJSON template.JS
}

func newChartCmd(flags *rootFlags) *cobra.Command {
	var outPath string
	var openAfter bool
	var showHistory bool

	cmd := &cobra.Command{
		Use:   "chart",
		Short: "Generate an HTML chart of sentiment scores vs price velocity",
		Long: `Produces a self-contained HTML file (Chart.js via CDN) with two panels:
  1. Scatter plot: sentiment score (x) vs price velocity % (y), sized by seller count
  2. Bar chart: top 10 products by sentiment score with velocity alongside

Opens the file in your default browser with --open.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if showHistory {
				return runHistoryChart(cmd, flags, outPath, openAfter)
			}
			return runSnapshotChart(cmd, flags, outPath, openAfter)
		},
	}

	cmd.Flags().StringVar(&outPath, "out", "/tmp/pokemon-tracker-chart.html", "Output HTML file path")
	cmd.Flags().BoolVar(&openAfter, "open", false, "Open the chart in the default browser after writing")
	cmd.Flags().BoolVar(&showHistory, "history", false, "Show 12-week sentiment vs price time-series instead of snapshot scatter")
	return cmd
}

func runSnapshotChart(cmd *cobra.Command, flags *rootFlags, outPath string, openAfter bool) error {
	db, err := store.Open(dbPath(flags))
	if err != nil {
		return fmt.Errorf("opening store: %w", err)
	}
	defer db.Close()

	listings, err := db.GetLatestListings(cmd.Context())
	if err != nil {
		return fmt.Errorf("loading listings: %w", err)
	}
	if len(listings) == 0 {
		return fmt.Errorf("no listings in database — run sync first")
	}

	sentimentMap, err := db.GetAllSentiment(cmd.Context())
	if err != nil {
		return fmt.Errorf("loading sentiment: %w", err)
	}

	ranked := computeRanking(listings)

	type productPoint struct {
		point chartPoint
		score float64
	}
	var points []productPoint
	for _, r := range ranked {
		score, ok := sentimentMap[r.ProductName]
		if !ok {
			continue
		}
		radius := clamp(float64(r.SellerCount)/8, 4, 22)
		points = append(points, productPoint{
			score: score,
			point: chartPoint{
				X:       score,
				Y:       r.Velocity,
				Label:   r.ProductName,
				Price:   r.AvgPriceNZD,
				Sellers: r.SellerCount,
				Rank:    r.Rank,
				Radius:  radius,
			},
		})
	}

	if len(points) == 0 {
		return fmt.Errorf("no products have both listings and sentiment scores — run sentiment-sync first")
	}

	hot, warm, neutral, cold := []chartPoint{}, []chartPoint{}, []chartPoint{}, []chartPoint{}
	for _, p := range points {
		switch {
		case p.score >= 0.65:
			hot = append(hot, p.point)
		case p.score >= 0.3:
			warm = append(warm, p.point)
		case p.score <= -0.3:
			cold = append(cold, p.point)
		default:
			neutral = append(neutral, p.point)
		}
	}

	sort.Slice(points, func(i, j int) bool { return points[i].score > points[j].score })
	top := points
	if len(top) > 10 {
		top = top[:10]
	}
	bar := chartBarData{}
	for _, p := range top {
		label := p.point.Label
		if len(label) > 38 {
			label = label[:35] + "..."
		}
		bar.Labels = append(bar.Labels, label)
		bar.Sentiment = append(bar.Sentiment, p.score)
		bar.Velocity = append(bar.Velocity, p.point.Y)
	}

	mustJSON := func(v any) template.JS {
		b, _ := json.Marshal(v)
		return template.JS(b)
	}

	tmplData := chartTmplData{
		GeneratedAt:  time.Now().Format("2006-01-02 15:04 NZT"),
		ProductCount: len(points),
		HotJSON:      mustJSON(hot),
		WarmJSON:     mustJSON(warm),
		NeutralJSON:  mustJSON(neutral),
		ColdJSON:     mustJSON(cold),
		BarJSON:      mustJSON(bar),
	}

	if flags.dryRun {
		logf(flags, "[dry-run] would write chart to %s (%d products, %d HOT, %d WARM, %d neutral, %d COLD)",
			outPath, len(points), len(hot), len(warm), len(neutral), len(cold))
		return nil
	}

	t, err := template.New("chart").Parse(chartHTMLTemplate)
	if err != nil {
		return fmt.Errorf("parsing template: %w", err)
	}

	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("creating output file: %w", err)
	}
	defer f.Close()

	if err := t.Execute(f, tmplData); err != nil {
		return fmt.Errorf("rendering template: %w", err)
	}

	logf(flags, "chart written to %s (%d products)", outPath, len(points))
	if openAfter {
		if err := exec.Command("open", outPath).Start(); err != nil {
			logf(flags, "warning: could not open browser: %v", err)
		}
	}
	return nil
}

func runHistoryChart(cmd *cobra.Command, flags *rootFlags, outPath string, openAfter bool) error {
	db, err := store.Open(dbPath(flags))
	if err != nil {
		return fmt.Errorf("opening store: %w", err)
	}
	defer db.Close()

	ctx := cmd.Context()
	const historyDays = 91 // 13 weeks + buffer

	sentimentMap, err := db.GetAllSentiment(ctx)
	if err != nil {
		return fmt.Errorf("loading sentiment: %w", err)
	}
	if len(sentimentMap) == 0 {
		return fmt.Errorf("no sentiment scores — run sentiment-sync first")
	}

	// Rank products by current sentiment, take top 5
	type scored struct {
		name  string
		score float64
	}
	var ranked []scored
	for name, score := range sentimentMap {
		ranked = append(ranked, scored{name, score})
	}
	sort.Slice(ranked, func(i, j int) bool { return ranked[i].score > ranked[j].score })
	if len(ranked) > 5 {
		ranked = ranked[:5]
	}

	var products []histProduct
	for _, r := range ranked {
		sentHist, _ := db.GetSentimentHistory(ctx, r.name, historyDays)
		priceHist, _ := db.PriceHistory(ctx, r.name, historyDays)

		hp := histProduct{Name: r.name}
		for _, pt := range sentHist {
			day := pt.ComputedAt
			if len(day) > 10 {
				day = day[:10]
			}
			hp.Sentiment = append(hp.Sentiment, histWeekPoint{DateStr: day, Value: pt.Score})
		}
		for _, pt := range priceHist {
			if pt.Source != "pricecharting" {
				continue
			}
			day := pt.SnappedAt
			if len(day) > 10 {
				day = day[:10]
			}
			hp.Price = append(hp.Price, histWeekPoint{DateStr: day, Value: pt.PriceNZD})
		}

		if len(hp.Sentiment) == 0 && len(hp.Price) == 0 {
			continue
		}
		products = append(products, hp)
	}

	if len(products) == 0 {
		return fmt.Errorf("no historical data found — run backfill-sentiment and pricecharting-history first")
	}

	b, _ := json.Marshal(products)
	tmplData := histTmplData{
		GeneratedAt:  time.Now().Format("2006-01-02 15:04 NZT"),
		ProductsJSON: template.JS(b),
	}

	if flags.dryRun {
		logf(flags, "[dry-run] would write history chart to %s (%d products)", outPath, len(products))
		for _, p := range products {
			logf(flags, "  %s: %d sentiment pts, %d price pts", truncate(p.Name, 40), len(p.Sentiment), len(p.Price))
		}
		return nil
	}

	t, err := template.New("histchart").Parse(histChartHTMLTemplate)
	if err != nil {
		return fmt.Errorf("parsing template: %w", err)
	}

	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("creating output file: %w", err)
	}
	defer f.Close()

	if err := t.Execute(f, tmplData); err != nil {
		return fmt.Errorf("rendering template: %w", err)
	}

	logf(flags, "history chart written to %s (%d products)", outPath, len(products))
	if openAfter {
		if err := exec.Command("open", outPath).Start(); err != nil {
			logf(flags, "warning: could not open browser: %v", err)
		}
	}
	return nil
}


const chartHTMLTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>Pokemon Tracker — Sentiment vs Price</title>
  <script src="https://cdn.jsdelivr.net/npm/chart.js@4/dist/chart.umd.min.js"></script>
  <style>
    * { box-sizing: border-box; margin: 0; padding: 0; }
    body { font-family: system-ui, -apple-system, sans-serif; background: #0f1117; color: #e0e0e0; padding: 2rem; }
    h1 { font-size: 1.4rem; color: #fff; margin-bottom: 0.3rem; }
    .meta { font-size: 0.82rem; color: #666; margin-bottom: 2rem; }
    .chart-wrap { background: #1a1d27; border-radius: 12px; padding: 1.5rem 1.5rem 1rem; margin-bottom: 2rem; max-width: 960px; }
    h2 { font-size: 0.9rem; color: #999; margin-bottom: 1.2rem; letter-spacing: 0.04em; text-transform: uppercase; }
    canvas { max-height: 500px; }
  </style>
</head>
<body>
  <h1>Pokemon Tracker — Sentiment vs Price</h1>
  <p class="meta">Generated {{.GeneratedAt}} &middot; {{.ProductCount}} products with sentiment scores &middot; dot size = seller count</p>

  <div class="chart-wrap">
    <h2>Scatter: Sentiment Score vs Price Velocity %</h2>
    <canvas id="scatter"></canvas>
  </div>

  <div class="chart-wrap">
    <h2>Top 10 by Sentiment Score</h2>
    <canvas id="bars"></canvas>
  </div>

  <script>
  const hot     = {{.HotJSON}};
  const warm    = {{.WarmJSON}};
  const neutral = {{.NeutralJSON}};
  const cold    = {{.ColdJSON}};
  const barData = {{.BarJSON}};

  function makeDataset(label, color, points) {
    return {
      label,
      data:               points.map(p => ({ x: p.x, y: p.y, meta: p })),
      backgroundColor:    color,
      pointBackgroundColor: color,
      pointRadius:        points.map(p => p.radius),
      pointHoverRadius:   points.map(p => p.radius + 3),
      showLine: false,
    };
  }

  // Scatter chart
  new Chart(document.getElementById('scatter'), {
    type: 'scatter',
    data: {
      datasets: [
        makeDataset('HOT (≥ 0.65)',   'rgba(220,60,60,0.85)',   hot),
        makeDataset('WARM (≥ 0.3)',   'rgba(230,150,30,0.85)',  warm),
        makeDataset('Neutral',        'rgba(140,140,160,0.72)', neutral),
        makeDataset('COLD (≤ −0.3)', 'rgba(60,120,230,0.85)',  cold),
      ]
    },
    options: {
      responsive: true,
      animation: false,
      plugins: {
        tooltip: {
          callbacks: {
            label(ctx) {
              const m = ctx.raw.meta;
              return [
                m.label,
                'Sentiment: ' + m.x.toFixed(2),
                'Velocity:  ' + m.y.toFixed(1) + '%',
                'Price:     $' + m.price.toFixed(2) + ' NZD',
                'Sellers:   ' + m.sellers,
                'Rank:      #' + m.rank,
              ];
            }
          },
          backgroundColor: 'rgba(20,24,36,0.96)',
          titleColor: '#fff',
          bodyColor: '#ccc',
          padding: 10,
        },
        legend: { labels: { color: '#aaa', pointStyle: 'circle', usePointStyle: true } }
      },
      scales: {
        x: {
          title: { display: true, text: 'Sentiment Score  (−1 = very negative → +1 = viral hype)', color: '#888' },
          min: -1.05, max: 1.05,
          grid: { color: '#22253a' },
          ticks: { color: '#777' }
        },
        y: {
          title: { display: true, text: 'Price Velocity % (7-day change)', color: '#888' },
          grid: { color: '#22253a' },
          ticks: { color: '#777', callback: v => v.toFixed(1) + '%' }
        }
      }
    }
  });

  // Bar chart (horizontal)
  new Chart(document.getElementById('bars'), {
    type: 'bar',
    data: {
      labels: barData.labels,
      datasets: [
        {
          label: 'Sentiment Score',
          data: barData.sentiment,
          backgroundColor: 'rgba(99,179,237,0.8)',
          borderRadius: 4,
        },
        {
          label: 'Velocity %',
          data: barData.velocity,
          backgroundColor: 'rgba(246,173,85,0.8)',
          borderRadius: 4,
        },
      ]
    },
    options: {
      indexAxis: 'y',
      responsive: true,
      animation: false,
      plugins: {
        legend: { labels: { color: '#aaa', usePointStyle: true } },
        tooltip: {
          backgroundColor: 'rgba(20,24,36,0.96)',
          bodyColor: '#ccc',
        }
      },
      scales: {
        x: {
          grid: { color: '#22253a' },
          ticks: { color: '#777' }
        },
        y: {
          ticks: { color: '#ccc', font: { size: 11 } }
        }
      }
    }
  });
  </script>
</body>
</html>`

const histChartHTMLTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>Pokemon Tracker — Sentiment vs Price History</title>
  <script src="https://cdn.jsdelivr.net/npm/chart.js@4/dist/chart.umd.min.js"></script>
  <script src="https://cdn.jsdelivr.net/npm/chartjs-adapter-date-fns@3/dist/chartjs-adapter-date-fns.bundle.min.js"></script>
  <style>
    * { box-sizing: border-box; margin: 0; padding: 0; }
    body { font-family: system-ui, -apple-system, sans-serif; background: #0f1117; color: #e0e0e0; padding: 2rem; }
    h1 { font-size: 1.4rem; color: #fff; margin-bottom: 0.3rem; }
    .meta { font-size: 0.82rem; color: #666; margin-bottom: 2rem; }
    .panel { background: #1a1d27; border-radius: 12px; padding: 1.5rem 1.5rem 1rem; margin-bottom: 2rem; max-width: 960px; }
    .panel h2 { font-size: 0.95rem; color: #ccc; margin-bottom: 0.3rem; }
    .panel .subtitle { font-size: 0.78rem; color: #555; margin-bottom: 1.2rem; }
    canvas { max-height: 280px; }
    .legend { display: flex; gap: 1.5rem; margin-top: 0.8rem; font-size: 0.78rem; color: #888; }
    .legend span::before { content: '—'; margin-right: 0.3rem; }
    .legend .sent::before { color: rgba(99,179,237,0.9); }
    .legend .price::before { color: rgba(246,173,85,0.9); }
    .no-data { color: #555; font-style: italic; font-size: 0.85rem; padding: 1rem 0; }
  </style>
</head>
<body>
  <h1>Pokemon Tracker — Backtest: Sentiment vs Price</h1>
  <p class="meta">Generated {{.GeneratedAt}} &middot; top-5 products by current sentiment &middot; blue = Reddit sentiment (left axis) &middot; orange = PriceCharting price NZD (right axis)</p>

  <script>
  const products = {{.ProductsJSON}};

  products.forEach((p, idx) => {
    const panel = document.createElement('div');
    panel.className = 'panel';

    const heading = document.createElement('h2');
    heading.textContent = p.name;
    panel.appendChild(heading);

    const subtitle = document.createElement('div');
    subtitle.className = 'subtitle';
    const sentPts = (p.sentiment || []).length;
    const pricePts = (p.price || []).length;
    subtitle.textContent = sentPts + ' sentiment points · ' + pricePts + ' price points';
    panel.appendChild(subtitle);

    if (sentPts === 0 && pricePts === 0) {
      const nd = document.createElement('p');
      nd.className = 'no-data';
      nd.textContent = 'No historical data — run backfill-sentiment and pricecharting-history';
      panel.appendChild(nd);
      document.body.appendChild(panel);
      return;
    }

    const canvas = document.createElement('canvas');
    canvas.id = 'chart-' + idx;
    panel.appendChild(canvas);

    const legend = document.createElement('div');
    legend.className = 'legend';
    legend.innerHTML = '<span class="sent">Sentiment score (−1 to +1)</span><span class="price">Price NZD</span>';
    panel.appendChild(legend);

    document.body.appendChild(panel);

    const sentData = (p.sentiment || []).map(pt => ({ x: pt.date, y: pt.value }));
    const priceData = (p.price || []).map(pt => ({ x: pt.date, y: pt.value }));

    new Chart(canvas, {
      type: 'line',
      data: {
        datasets: [
          {
            label: 'Sentiment',
            data: sentData,
            borderColor: 'rgba(99,179,237,0.9)',
            backgroundColor: 'rgba(99,179,237,0.15)',
            pointRadius: 4,
            pointHoverRadius: 6,
            tension: 0.3,
            yAxisID: 'ySent',
          },
          {
            label: 'Price NZD',
            data: priceData,
            borderColor: 'rgba(246,173,85,0.9)',
            backgroundColor: 'rgba(246,173,85,0.12)',
            pointRadius: 5,
            pointHoverRadius: 7,
            tension: 0.3,
            yAxisID: 'yPrice',
          },
        ]
      },
      options: {
        responsive: true,
        animation: false,
        interaction: { mode: 'index', intersect: false },
        plugins: {
          legend: { display: false },
          tooltip: {
            backgroundColor: 'rgba(20,24,36,0.96)',
            titleColor: '#aaa',
            bodyColor: '#ccc',
            callbacks: {
              label(ctx) {
                if (ctx.datasetIndex === 0) return 'Sentiment: ' + ctx.parsed.y.toFixed(2);
                return 'Price: $' + ctx.parsed.y.toFixed(2) + ' NZD';
              }
            }
          }
        },
        scales: {
          x: {
            type: 'time',
            time: { unit: 'week', tooltipFormat: 'yyyy-MM-dd' },
            grid: { color: '#22253a' },
            ticks: { color: '#777', maxRotation: 0 },
          },
          ySent: {
            position: 'left',
            min: -1,
            max: 1,
            title: { display: true, text: 'Sentiment', color: 'rgba(99,179,237,0.7)', font: { size: 11 } },
            grid: { color: '#22253a' },
            ticks: {
              color: 'rgba(99,179,237,0.7)',
              callback: v => v.toFixed(1),
            }
          },
          yPrice: {
            position: 'right',
            title: { display: true, text: 'Price NZD', color: 'rgba(246,173,85,0.7)', font: { size: 11 } },
            grid: { drawOnChartArea: false },
            ticks: {
              color: 'rgba(246,173,85,0.7)',
              callback: v => '$' + v.toFixed(0),
            }
          }
        }
      }
    });
  });
  </script>
</body>
</html>`
