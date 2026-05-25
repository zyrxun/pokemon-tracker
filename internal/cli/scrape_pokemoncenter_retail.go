// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"pokemon-tracker/internal/store"
)

// Candidate category slugs — the scraper skips any that return a 404.
var pcRetailCategories = []string{
	"booster-packs",
	"booster-pack",
	"elite-trainer-box",
	"elite-trainer-boxes",
	"booster-box",
	"booster-boxes",
	"booster-boxes-and-cases",
	"tins",
	"collections",
	"collections-and-packs",
	"special-collections",
	"premium-collections",
	"theme-decks",
	"battle-decks",
	"trainer-toolkits",
	"v-battle-decks",
}

// pcRetailProduct is raw data extracted from a Pokemon Center product tile.
type pcRetailProduct struct {
	Name     string `json:"name"`
	Price    string `json:"price"`
	Currency string `json:"currency"`
	URL      string `json:"url"`
	InStock  bool   `json:"inStock"`
}

// isPCTCGProduct accepts any sealed Pokemon TCG product on the Pokemon Center
// site. Much more permissive than isPokemonSealedGo because every product on
// pokemoncenter.com is already Pokemon — we just want to exclude non-card
// items (plushies, accessories, games, apparel).
func isPCTCGProduct(name string) bool {
	t := strings.ToLower(name)
	// Reject obvious non-card categories
	for _, skip := range []string{
		"plush", "figure", "pin", "hat", "shirt", "hoodie", "bag", "sleeve",
		"binder", "portfolio", "deck box", "playmat", "dice", "coin",
		"poster", "mug", "puzzle", "funko", "lego", "video game",
	} {
		if strings.Contains(t, skip) {
			return false
		}
	}
	// Accept anything with a TCG product keyword
	for _, keep := range []string{
		"booster", "elite trainer", "etb", "tin", "collection",
		"deck", "pack", "bundle", "box", "toolkit",
	} {
		if strings.Contains(t, keep) {
			return true
		}
	}
	return false
}

// scrapePokemonCenterRetail launches headless Chrome, navigates every PC
// category page (with NZ locale), and returns retail stock rows.
func scrapePokemonCenterRetail(ctx context.Context, logfn func(string, ...any)) ([]store.RetailStockRow, error) {
	// Build options WITHOUT headless — visible browser bypasses Incapsula fingerprinting entirely.
	// A Chrome window will briefly appear on screen during the scrape.
	opts := []chromedp.ExecAllocatorOption{
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("window-size", "1280,900"),
		chromedp.Flag("disable-extensions", true),
		chromedp.UserAgent("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"),
	}

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx, opts...)
	defer cancelAlloc()

	chromeCtx, cancelChrome := chromedp.NewContext(allocCtx)
	defer cancelChrome()

	// Inject evasion scripts before every page load.
	if err := chromedp.Run(chromeCtx, chromedp.ActionFunc(func(ctx context.Context) error {
		_, err := page.AddScriptToEvaluateOnNewDocument(`
			Object.defineProperty(navigator,'webdriver',{get:()=>undefined});
			window.chrome={runtime:{}};
			Object.defineProperty(navigator,'plugins',{get:()=>[1,2,3,4,5]});
			Object.defineProperty(navigator,'languages',{get:()=>['en-NZ','en']});
		`).Do(ctx)
		return err
	})); err != nil {
		return nil, fmt.Errorf("inject evasion script: %w", err)
	}

	// Load homepage — gives Incapsula time to solve its JS challenge.
	logfn("  pokemoncenter: loading homepage...")
	if err := chromedp.Run(chromeCtx,
		chromedp.Navigate("https://www.pokemoncenter.com/"),
		chromedp.Sleep(8*time.Second),
		chromedp.Evaluate(`document.cookie='preferredLocale=en-NZ;path=/';document.cookie='country=NZ;path=/';`, nil),
	); err != nil {
		return nil, fmt.Errorf("loading homepage: %w", err)
	}

	fxRate, _ := LiveUSDToNZD()
	if fxRate == 0 {
		fxRate = 1.65
	}

	seen := map[string]bool{}
	var allRows []store.RetailStockRow

	for _, slug := range pcRetailCategories {
		catURL := "https://www.pokemoncenter.com/category/" + slug

		// Navigate and wait for real content (Incapsula needs ~5-8s to clear).
		var title string
		if err := chromedp.Run(chromeCtx,
			chromedp.Navigate(catURL),
			chromedp.Sleep(6*time.Second),
			chromedp.Title(&title),
		); err != nil {
			logfn("  pokemoncenter/%s: nav error: %v", slug, err)
			continue
		}
		// Skip definitive 404s; keep going if Incapsula is still loading (title="pokemoncenter.com").
		if strings.Contains(title, "404") || strings.Contains(title, "Not Found") {
			logfn("  pokemoncenter/%s: 404, skipping", slug)
			continue
		}

		products, err := extractPCProducts(chromeCtx)
		if err != nil {
			logfn("  pokemoncenter/%s: extract error: %v", slug, err)
			continue
		}

		var added int
		for _, p := range products {
			if p.Name == "" || p.Price == "" {
				continue
			}
			if !isPCTCGProduct(p.Name) {
				continue
			}
			price, err := strconv.ParseFloat(strings.TrimSpace(p.Price), 64)
			if err != nil || price <= 0 {
				continue
			}
			priceNZD := price
			if strings.ToUpper(p.Currency) == "USD" {
				priceNZD = math.Round(price*fxRate*100) / 100
			}
			if seen[p.Name] {
				continue
			}
			seen[p.Name] = true
			allRows = append(allRows, store.RetailStockRow{
				ProductName: p.Name,
				Site:        "pokemoncenter",
				URL:         p.URL,
				PriceNZD:    priceNZD,
				InStock:     p.InStock,
			})
			added++
		}
		logfn("  pokemoncenter/%s (%s): %d products", slug, title, added)
		time.Sleep(2 * time.Second)
	}

	return allRows, nil
}

// extractPCProducts clicks "Load More" until exhausted then extracts all
// product data from the current page via JSON-LD structured data.
func extractPCProducts(ctx context.Context) ([]pcRetailProduct, error) {
	// Click "Load More" up to 15 times.
	for range 15 {
		var clicked bool
		_ = chromedp.Run(ctx, chromedp.Evaluate(`(function(){
			var btn=document.querySelector('[class*="load-more" i],[class*="loadMore" i],button[data-testid*="load" i],[aria-label*="load more" i]');
			if(!btn)return false;
			btn.click();
			return true;
		})()`, &clicked))
		if !clicked {
			break
		}
		_ = chromedp.Run(ctx, chromedp.Sleep(2*time.Second))
	}

	var productsJSON string
	if err := chromedp.Run(ctx, chromedp.Evaluate(`(function(){
		var results=[];

		// JSON-LD: individual Product entries (most reliable on pokemoncenter.com)
		document.querySelectorAll('script[type="application/ld+json"]').forEach(function(s){
			try{
				var d=JSON.parse(s.textContent);
				var items=[];
				if(d['@type']==='ItemList'&&d.itemListElement){
					d.itemListElement.forEach(function(el){items.push(el.item||el);});
				} else if(d['@type']==='Product'){
					items.push(d);
				}
				items.forEach(function(it){
					if(!it||!it.name)return;
					var offers=it.offers||{};
					var price=offers.price||offers.lowPrice||'';
					if(!price)return;
					results.push({
						name:it.name,
						price:String(price),
						currency:offers.priceCurrency||'NZD',
						url:it.url||it['@id']||'',
						inStock:(offers.availability||'').indexOf('OutOfStock')===-1,
					});
				});
			}catch(e){}
		});
		if(results.length>0)return JSON.stringify(results);

		// DOM fallback with hashed class prefix matching (pokemoncenter uses CSS Modules)
		var tileSelectors=[
			'[class*="product-box"]','[class*="productBox"]',
			'[class*="product-tile"]','[class*="productTile"]',
			'[class*="ProductCard"]','[class*="product-card"]',
		];
		for(var si=0;si<tileSelectors.length;si++){
			var tiles=document.querySelectorAll(tileSelectors[si]);
			if(tiles.length===0)continue;
			tiles.forEach(function(tile){
				var nameEl=tile.querySelector('[class*="product-title"],[class*="productTitle"],[class*="name" i],h2,h3');
				var priceEl=tile.querySelector('[class*="product-price"],[class*="productPrice"],[class*="price" i]');
				if(!nameEl||!priceEl)return;
				var priceRaw=priceEl.getAttribute('content')||priceEl.textContent||'';
				var priceNum=priceRaw.replace(/[^0-9.]/g,'');
				if(!priceNum)return;
				var link=tile.querySelector('a');
				var oos=tile.querySelector('[class*="product-image-oos" i],[class*="out-of-stock" i],[class*="notify" i]');
				results.push({
					name:nameEl.textContent.trim().replace(/\s+/g,' '),
					price:priceNum,
					currency:'NZD',
					url:link?link.href:'',
					inStock:!oos,
				});
			});
			if(results.length>0)break;
		}
		return JSON.stringify(results);
	})()`, &productsJSON)); err != nil {
		return nil, fmt.Errorf("JS extraction: %w", err)
	}

	var products []pcRetailProduct
	if err := json.Unmarshal([]byte(productsJSON), &products); err != nil {
		return nil, fmt.Errorf("parsing products JSON: %w", err)
	}
	return products, nil
}
