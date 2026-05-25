// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"pokemon-tracker/internal/store"
)

// ── styles ────────────────────────────────────────────────────────────────────

var (
	styleHeader    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	styleSelected  = lipgloss.NewStyle().Background(lipgloss.Color("57")).Foreground(lipgloss.Color("255"))
	styleDim       = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	styleGreen     = lipgloss.NewStyle().Foreground(lipgloss.Color("82"))
	styleRed       = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	styleYellow    = lipgloss.NewStyle().Foreground(lipgloss.Color("226"))
	styleInStock   = lipgloss.NewStyle().Foreground(lipgloss.Color("82")).Bold(true)
	styleOutStock  = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
)

// ── tick message ──────────────────────────────────────────────────────────────

type tickMsg time.Time

func tickCmd(interval time.Duration) tea.Cmd {
	return tea.Tick(interval, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// ── data load messages ────────────────────────────────────────────────────────

type listingsMsg struct {
	ranked       []rankedBox
	lastSync     map[string]string
	alerts       []store.AlertRow
	stockMap     map[string][]string // canonical product name → in-stock site abbreviations
	hypeMap      map[string]float64  // canonical product name → sentiment score
	divergenceMap map[string]float64 // canonical product name → divergence (sentiment - price_z)
}

type detailMsg struct {
	history []store.PricePoint
	retail  []store.RetailStockRow
}

// ── model ─────────────────────────────────────────────────────────────────────

type viewMode int

const (
	viewList   viewMode = iota
	viewDetail
)

var siteAbbrev = map[string]string{
	"jbhifi":        "JB",
	"thewarehouse":  "TWH",
	"kmart":         "KM",
	"farmers":       "FMR",
	"mightyape":     "MA",
	"cardmerchant":  "CM",
}

type model struct {
	db          *store.Store
	flags       *rootFlags
	watchSecs   int
	top         int
	mode        viewMode
	cursor      int
	ranked      []rankedBox
	lastSync    map[string]string
	alerts        []store.AlertRow
	stockMap      map[string][]string
	hypeMap       map[string]float64
	divergenceMap map[string]float64
	history       []store.PricePoint
	retail      []store.RetailStockRow
	detailName  string
	width       int
	height      int
	loading     bool
}

func initialModel(db *store.Store, flags *rootFlags, top, watchSecs int) model {
	return model{
		db:        db,
		flags:     flags,
		watchSecs: watchSecs,
		top:       top,
		loading:   true,
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.loadListings(), tickCmd(time.Duration(m.watchSecs)*time.Second))
}

func (m model) loadListings() tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		listings, _ := m.db.GetLatestListings(ctx)
		ranked := computeRanking(listings)
		if m.top > 0 && m.top < len(ranked) {
			ranked = ranked[:m.top]
		}
		lastSync, _ := m.db.LastSyncPerSource(ctx)
		alerts, _ := m.db.GetRecentAlerts(ctx, 3)

		// Build stock map: canonical name → in-stock site abbreviations
		// Use canonical→retail-per-site matching (same logic as loadDetail) for consistency.
		stockMap := map[string][]string{}
		if allRetail, err := m.db.GetAllLatestRetailStock(ctx); err == nil {
			bySite := map[string][]store.RetailStockRow{}
			for _, r := range allRetail {
				bySite[r.Site] = append(bySite[r.Site], r)
			}
			for _, box := range ranked {
				for site, rows := range bySite {
					// Check alias first
					var bestName string
					for _, r := range rows {
						if canonical, ok, _ := m.db.ResolveAlias(ctx, r.ProductName); ok {
							if strings.EqualFold(canonical, box.ProductName) {
								bestName = r.ProductName
								break
							}
						}
					}
					if bestName == "" {
						names := make([]string, len(rows))
						for i, r := range rows {
							names[i] = r.ProductName
						}
						bestName, _ = bestMatch(box.ProductName, names)
					}
					if bestName == "" {
						continue
					}
					// Check if the matched retail product is in stock
					for _, r := range rows {
						if r.ProductName == bestName && r.InStock {
							abbrev := siteAbbrev[site]
							if abbrev == "" {
								abbrev = site
							}
							stockMap[box.ProductName] = append(stockMap[box.ProductName], abbrev)
							break
						}
					}
				}
			}
		}

		hypeMap, _ := m.db.GetAllSentiment(ctx)
		divergenceMap := map[string]float64{}
		for name, sentScore := range hypeMap {
			history, _ := m.db.PriceHistory(ctx, name, 90)
			if len(history) >= minPriceHistoryPoints {
				pz := computePriceZScore(history)
				divergenceMap[name] = sentScore - clamp(pz, -2, 2)
			}
		}
		return listingsMsg{ranked: ranked, lastSync: lastSync, alerts: alerts, stockMap: stockMap, hypeMap: hypeMap, divergenceMap: divergenceMap}
	}
}

func (m model) loadDetail(productName string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		history, _ := m.db.PriceHistory(ctx, productName, 30)

		// Group all latest retail rows by site, pick best match per site
		allRetail, _ := m.db.GetAllLatestRetailStock(ctx)
		bySite := map[string][]store.RetailStockRow{}
		for _, r := range allRetail {
			bySite[r.Site] = append(bySite[r.Site], r)
		}
		var retail []store.RetailStockRow
		for _, rows := range bySite {
			// Check for an alias match first
			var bestName string
			for _, r := range rows {
				if canonical, ok, _ := m.db.ResolveAlias(ctx, r.ProductName); ok {
					if strings.EqualFold(canonical, productName) {
						bestName = r.ProductName
						break
					}
				}
			}
			// Fall back to fuzzy match across all names in this site
			if bestName == "" {
				names := make([]string, len(rows))
				for i, r := range rows {
					names[i] = r.ProductName
				}
				bestName, _ = bestMatch(productName, names)
			}
			if bestName == "" {
				continue
			}
			for _, r := range rows {
				if r.ProductName == bestName {
					retail = append(retail, r)
				}
			}
		}
		return detailMsg{history: history, retail: retail}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case tickMsg:
		if m.mode == viewList {
			return m, tea.Batch(m.loadListings(), tickCmd(time.Duration(m.watchSecs)*time.Second))
		}
		return m, tickCmd(time.Duration(m.watchSecs) * time.Second)

	case listingsMsg:
		m.ranked = msg.ranked
		m.lastSync = msg.lastSync
		m.alerts = msg.alerts
		m.stockMap = msg.stockMap
		m.hypeMap = msg.hypeMap
		m.divergenceMap = msg.divergenceMap
		m.loading = false
		if m.cursor >= len(m.ranked) && len(m.ranked) > 0 {
			m.cursor = len(m.ranked) - 1
		}

	case detailMsg:
		m.history = msg.history
		m.retail = msg.retail
		m.loading = false

	case tea.KeyMsg:
		switch m.mode {
		case viewList:
			switch msg.String() {
			case "q", "ctrl+c":
				return m, tea.Quit
			case "up", "k":
				if m.cursor > 0 {
					m.cursor--
				}
			case "down", "j":
				if m.cursor < len(m.ranked)-1 {
					m.cursor++
				}
			case "enter", " ":
				if len(m.ranked) > 0 {
					m.detailName = m.ranked[m.cursor].ProductName
					m.mode = viewDetail
					m.loading = true
					return m, m.loadDetail(m.detailName)
				}
			}
		case viewDetail:
			switch msg.String() {
			case "q", "ctrl+c":
				return m, tea.Quit
			case "esc", "backspace", "b":
				m.mode = viewList
				m.history = nil
				m.retail = nil
			}
		}
	}
	return m, nil
}

func (m model) View() string {
	if m.mode == viewDetail {
		return m.viewDetail()
	}
	return m.viewList()
}

// ── list view ─────────────────────────────────────────────────────────────────

func (m model) viewList() string {
	var b strings.Builder

	now := time.Now().Format("2006-01-02 15:04 NZST")
	b.WriteString(styleHeader.Render("POKEMON BOX TRACKER") + "  " + styleDim.Render(now) + "\n")

	// Source status — only show active sources
	sources := []string{"tcgplayer", "pokemoncenter", "jbhifi", "thewarehouse", "cardmerchant", "kmart", "farmers"}
	var parts []string
	for _, src := range sources {
		ts := m.lastSync[src]
		if ts == "" {
			parts = append(parts, styleDim.Render(src+" ✗"))
		} else {
			parts = append(parts, styleGreen.Render(src)+" "+styleDim.Render(sinceLabel(ts)))
		}
	}
	b.WriteString(strings.Join(parts, "  ") + "\n")
	b.WriteString(strings.Repeat("─", min(m.width, 90)) + "\n")
	b.WriteString(styleDim.Render("↑/↓ navigate  Enter = detail  q = quit") + "\n")
	b.WriteString(strings.Repeat("─", min(m.width, 90)) + "\n")

	if m.loading {
		b.WriteString("Loading...\n")
		return b.String()
	}
	if len(m.ranked) == 0 {
		b.WriteString("No data — run `pokemon-tracker sync` first\n")
		return b.String()
	}

	// Column header
	header := fmt.Sprintf("%-3s  %-32s  %-8s  %-7s  %-6s  %-8s  %-5s  %-6s  %s",
		"#", "NAME", "PRICE NZD", "SCORE", "VEL%", "±RETAIL%", "TREND", "HYPE", "STOCK")
	b.WriteString(styleDim.Render(header) + "\n")

	for i, r := range m.ranked {
		base := fmt.Sprintf("%-3d  %-32s  $%-7.2f  %-7.3f  %-6.1f  %-8.1f%%  %s  ",
			r.Rank, truncate(r.ProductName, 32), r.AvgPriceNZD,
			r.Score, r.Velocity, r.RetailGapPct, trendArrow(r.Velocity))
		score, hasHype := m.hypeMap[r.ProductName]
		div, hasDivergence := m.divergenceMap[r.ProductName]
		hype := hypeLabel(score, hasHype, div, hasDivergence)
		sites := m.stockMap[r.ProductName]
		var stockStr string
		if len(sites) > 0 {
			stockStr = styleInStock.Render(strings.Join(sites, " "))
		} else {
			stockStr = styleDim.Render("–")
		}
		if i == m.cursor {
			b.WriteString(styleSelected.Render(base) + hype + "  " + stockStr + "\n")
		} else {
			b.WriteString(base + hype + "  " + stockStr + "\n")
		}
	}

	// Recent alerts
	b.WriteString("\n")
	if len(m.alerts) == 0 {
		b.WriteString(styleDim.Render("Recent alerts: none") + "\n")
	} else {
		b.WriteString(styleDim.Render("Recent alerts:") + "\n")
		for _, a := range m.alerts {
			ts := a.SentAt
			if len(ts) >= 16 {
				ts = ts[11:16]
			}
			b.WriteString(styleDim.Render(fmt.Sprintf("  [%s] %-14s %s", ts, a.AlertType, truncate(a.Message, 60))) + "\n")
		}
	}
	return b.String()
}

// ── detail view ───────────────────────────────────────────────────────────────

func (m model) viewDetail() string {
	var b strings.Builder

	b.WriteString(styleHeader.Render(m.detailName) + "\n")
	b.WriteString(styleDim.Render("Esc/b = back  q = quit") + "\n")
	b.WriteString(strings.Repeat("─", min(m.width, 90)) + "\n")

	if m.loading {
		b.WriteString("Loading...\n")
		return b.String()
	}

	// NZ Retail availability
	b.WriteString(styleHeader.Render("NZ Retail Availability") + "\n")
	if len(m.retail) == 0 {
		b.WriteString(styleDim.Render("  No retail data yet — scrapers not run for this product") + "\n")
	} else {
		for _, r := range m.retail {
			stockStr := styleOutStock.Render("OUT OF STOCK")
			if r.InStock {
				stockStr = styleInStock.Render("IN STOCK")
			}
			loc := ""
			if r.Location != "" {
				loc = "  " + styleDim.Render(r.Location)
			}
			b.WriteString(fmt.Sprintf("  %-20s %s  $%.2f NZD%s\n",
				r.Site, stockStr, r.PriceNZD, loc))
			if r.URL != "" {
				checkWebsite := strings.Contains(r.Location, "check website") || strings.Contains(r.Location, "limited")
				if checkWebsite {
					b.WriteString("  " + styleYellow.Render("→ check stores: "+r.URL) + "\n")
				} else {
					b.WriteString("  " + styleDim.Render(r.URL) + "\n")
				}
			}
		}
	}

	b.WriteString("\n")
	b.WriteString(styleHeader.Render("30-Day Price History") + "\n")

	if len(m.history) == 0 {
		b.WriteString(styleDim.Render("  No price history yet") + "\n")
		return b.String()
	}

	// Group by source and render a simple sparkline-style table
	bySource := map[string][]store.PricePoint{}
	for _, p := range m.history {
		bySource[p.Source] = append(bySource[p.Source], p)
	}

	// Sorted source names for deterministic order
	srcNames := make([]string, 0, len(bySource))
	for src := range bySource {
		srcNames = append(srcNames, src)
	}
	sort.Strings(srcNames)

	for _, src := range srcNames {
		pts := bySource[src]
		if len(pts) == 0 {
			continue
		}

		var sum, lo, hi float64
		lo = pts[0].PriceNZD
		hi = pts[0].PriceNZD
		for _, pt := range pts {
			sum += pt.PriceNZD
			if pt.PriceNZD < lo {
				lo = pt.PriceNZD
			}
			if pt.PriceNZD > hi {
				hi = pt.PriceNZD
			}
		}
		avg := sum / float64(len(pts))

		b.WriteString(fmt.Sprintf("  %s\n", styleYellow.Render(src)))
		b.WriteString("  " + sparkline(pts, lo, hi) + "\n")
		b.WriteString(fmt.Sprintf("  %s  lo $%.2f  avg $%.2f  hi $%.2f\n\n",
			styleDim.Render(fmt.Sprintf("(%d snapshots)", len(pts))), lo, avg, hi))
	}

	return b.String()
}

// ── helpers ───────────────────────────────────────────────────────────────────

var sparkBars = []rune("▁▂▃▄▅▆▇█")

func sparkline(pts []store.PricePoint, lo, hi float64) string {
	// Cap at 60 points so it fits the terminal
	if len(pts) > 60 {
		pts = pts[len(pts)-60:]
	}
	rng := hi - lo
	var sb strings.Builder
	for _, pt := range pts {
		var idx int
		if rng > 0 {
			idx = int((pt.PriceNZD - lo) / rng * float64(len(sparkBars)-1))
			if idx >= len(sparkBars) {
				idx = len(sparkBars) - 1
			}
		}
		// Color: low=green, high=red, middle=yellow
		ch := string(sparkBars[idx])
		switch {
		case idx >= len(sparkBars)*2/3:
			sb.WriteString(styleRed.Render(ch))
		case idx >= len(sparkBars)/3:
			sb.WriteString(styleYellow.Render(ch))
		default:
			sb.WriteString(styleGreen.Render(ch))
		}
	}
	// Append current price
	last := pts[len(pts)-1]
	sb.WriteString(styleDim.Render(fmt.Sprintf("  $%.2f", last.PriceNZD)))
	return sb.String()
}

func hypeLabel(score float64, hasSentiment bool, divergence float64, hasDivergence bool) string {
	if !hasSentiment {
		return styleDim.Render("  –   ")
	}
	if hasDivergence {
		switch {
		case divergence > divergenceOpportunityThreshold:
			return styleRed.Render(" HOT↑ ")  // hot, price not yet moved
		case divergence < -divergenceOpportunityThreshold:
			return styleDim.Render(" DIST ")  // distribution phase
		case score >= 0.5:
			return styleYellow.Render(" HOT= ")  // hot but priced in
		case score >= 0.2:
			return styleYellow.Render(" WARM ")
		case score <= -0.3:
			return styleDim.Render(" COLD ")
		default:
			return styleDim.Render("  –   ")
		}
	}
	// Insufficient price history — fall back to raw sentiment label
	switch {
	case score >= 0.5:
		return styleRed.Render(" HOT? ")  // ? = no price history to confirm
	case score >= 0.2:
		return styleYellow.Render(" WARM ")
	case score <= -0.3:
		return styleDim.Render(" COLD ")
	default:
		return styleDim.Render("  –   ")
	}
}

func trendArrow(velocity float64) string {
	switch {
	case velocity > 10:
		return styleRed.Render("↑↑")
	case velocity > 2:
		return styleYellow.Render("↑")
	case velocity < -10:
		return styleGreen.Render("↓↓")
	case velocity < -2:
		return styleGreen.Render("↓")
	default:
		return styleDim.Render("→")
	}
}

func sinceLabel(ts string) string {
	if ts == "" {
		return "never"
	}
	t, err := time.Parse("2006-01-02T15:04:05Z", ts)
	if err != nil {
		t, err = time.Parse("2006-01-02 15:04:05", ts)
	}
	if err != nil {
		return "?"
	}
	d := time.Since(t).Round(time.Minute)
	if d < time.Minute {
		return "just now"
	}
	return fmt.Sprintf("%dm ago", int(d.Minutes()))
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n-1]) + "…"
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ── cobra command ─────────────────────────────────────────────────────────────

func newDashboardCmd(flags *rootFlags) *cobra.Command {
	var top, watchSecs int

	cmd := &cobra.Command{
		Use:   "dashboard",
		Short: "Interactive terminal dashboard of ranked Pokemon boxes",
		Example: strings.TrimSpace(`
  pokemon-tracker dashboard
  pokemon-tracker dashboard --top 15
  pokemon-tracker dashboard --watch 30`),
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := store.Open(dbPath(flags))
			if err != nil {
				return fmt.Errorf("opening store: %w", err)
			}
			defer db.Close()

			if watchSecs <= 0 {
				watchSecs = 30
			}

			m := initialModel(db, flags, top, watchSecs)
			p := tea.NewProgram(m, tea.WithAltScreen())
			_, err = p.Run()
			return err
		},
	}
	cmd.Flags().IntVar(&top, "top", 20, "Number of boxes to display")
	cmd.Flags().IntVar(&watchSecs, "watch", 30, "Auto-refresh interval in seconds")
	return cmd
}

var _ = store.BoxListing{}
