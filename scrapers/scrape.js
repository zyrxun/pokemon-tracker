// Playwright scraper for NZ retail Pokemon box stock.
// Usage: node scrape.js <site>
//        node scrape.js capture-har <site>
// Output: JSON array of { product_name, site, url, price_nzd, in_stock, location }

import { addExtra } from 'playwright-extra';
import { chromium as chromiumBase } from 'playwright';
import StealthPlugin from 'puppeteer-extra-plugin-stealth';
import { promises as fs } from 'fs';
import os from 'os';
import path from 'path';

const chromium = addExtra(chromiumBase);
chromium.use(StealthPlugin());

const SITE = process.argv[2];
if (!SITE) {
  console.error('Usage: node scrape.js <site>');
  console.error('       node scrape.js capture-har <site>');
  process.exit(1);
}

// ── HAR capture mode ──────────────────────────────────────────────────────────

const captureUrls = {
  kmart:         'https://www.kmart.co.nz/category/toys-games/card-games/',
  farmers:       'https://www.farmers.co.nz/search?q=pokemon',
  mightyape:     'https://www.mightyape.co.nz/games/trading-card-games/pokemon/sealed-product',
  // For pokemoncenter, browse through each /category/* page listed below,
  // then press Enter. HAR stores the full page HTML so we extract JSON-LD offline.
  pokemoncenter: 'https://www.pokemoncenter.com/',
};

if (SITE === 'capture-har') {
  const targetSite = process.argv[3];
  if (!targetSite) {
    console.error('Usage: node scrape.js capture-har <site>');
    process.exit(1);
  }
  await captureHar(targetSite);
  process.exit(0);
}

// Pokemon Center: accept any sealed TCG product (everything on PC IS Pokemon)
const PC_SKIP = ['plush', 'figure', 'pin ', 'hat ', 'shirt', 'hoodie', 'bag', 'sleeve',
  'binder', 'portfolio', 'deck box', 'playmat', 'dice', 'coin', 'poster', 'mug', 'puzzle',
  'funko', 'lego', 'video game'];
const PC_KEEP = ['booster', 'elite trainer', 'etb', 'tin', 'collection', 'deck', 'pack', 'bundle', 'box', 'toolkit'];

function isPCProduct(name) {
  const t = name.toLowerCase();
  if (PC_SKIP.some(k => t.includes(k))) return false;
  return PC_KEEP.some(k => t.includes(k));
}

// Category slugs to try — invalid ones are auto-skipped via title check.
const PC_CATEGORIES = [
  'booster-packs', 'elite-trainer-box', 'elite-trainer-boxes',
  'booster-box', 'booster-boxes', 'booster-boxes-and-cases',
  'tins', 'collections', 'collections-and-packs',
  'special-collections', 'premium-collections',
  'theme-decks', 'battle-decks', 'trainer-toolkits',
];

// ── Normal scrape mode ────────────────────────────────────────────────────────

const SCRAPERS = {
  thewarehouse:  scrapeTheWarehouse,
  kmart:         scrapeKmart,
  farmers:       scrapeFarmers,
  jbhifi:        scrapeJBHiFi,
  toysworld:     scrapeToysWorld,
  mightyape:     scrapeMightyApe,
  pokemoncenter: scrapePokemonCenter,
};

const fn = SCRAPERS[SITE];
if (!fn) {
  console.error(`Unknown site: ${SITE}. Valid: ${Object.keys(SCRAPERS).join(', ')}`);
  process.exit(1);
}

const POKEMON_KEYWORDS = [
  'booster box', 'booster bundle', 'elite trainer', 'etb', 'collection box',
  'blister', ' tin', 'premium collection', 'ultra premium', 'build and battle',
  'gift box', 'trainer box',
];

function isPokemonSealed(title) {
  const t = title.toLowerCase();
  if (!t.includes('pokemon') && !t.includes('pokémon')) return false;
  return POKEMON_KEYWORDS.some(k => t.includes(k));
}

const browser = await chromium.launch({ headless: true });
try {
  const results = await fn(browser);
  console.log(JSON.stringify(results));
} catch (e) {
  console.error(`Scrape failed for ${SITE}: ${e.message}`);
  process.exit(1);
} finally {
  await browser.close();
}

// ── HAR helpers ───────────────────────────────────────────────────────────────

async function captureHar(site) {
  if (!captureUrls[site]) {
    console.error(`Unknown site for capture-har: ${site}. Valid: ${Object.keys(captureUrls).join(', ')}`);
    process.exit(1);
  }
  const harDir = path.join(os.homedir(), '.config', 'pokemon-tracker', 'har');
  await fs.mkdir(harDir, { recursive: true });
  const harFilePath = path.join(harDir, `${site}.har`);

  const browser = await chromium.launch({ headless: false });
  const context = await browser.newContext({ recordHar: { path: harFilePath } });
  const page = await context.newPage();
  await page.goto(captureUrls[site]);
  console.error(`\nBrowser open — browse to Pokemon products, then press Enter here when done.\n`);
  await new Promise(resolve => process.stdin.once('data', resolve));
  await context.close(); // flushes HAR to disk
  await browser.close();
  console.log(JSON.stringify({ har_path: harFilePath }));
}

async function loadHarCookies(site, domain) {
  const harFilePath = path.join(os.homedir(), '.config', 'pokemon-tracker', 'har', `${site}.har`);
  try {
    const raw = await fs.readFile(harFilePath, 'utf8');
    const har = JSON.parse(raw);
    const seen = new Set();
    const cookies = [];
    for (const entry of har.log.entries) {
      if (!entry.request.url.includes(domain)) continue;
      for (const header of entry.request.headers) {
        if (header.name.toLowerCase() !== 'cookie') continue;
        for (const pair of header.value.split(';')) {
          const eqIdx = pair.indexOf('=');
          if (eqIdx < 0) continue;
          const name = pair.slice(0, eqIdx).trim();
          const value = pair.slice(eqIdx + 1).trim();
          if (!name || seen.has(name)) continue;
          seen.add(name);
          cookies.push({ name, value, domain: `.${domain}`, path: '/' });
        }
      }
    }
    return cookies;
  } catch {
    return [];
  }
}

// ── helpers ───────────────────────────────────────────────────────────────────

async function newPage(browser, cookies) {
  const ctx = await browser.newContext({
    userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36',
    locale: 'en-NZ',
    viewport: { width: 1280, height: 900 },
    extraHTTPHeaders: {
      'Accept-Language': 'en-NZ,en;q=0.9',
    },
  });
  if (cookies && cookies.length > 0) {
    await ctx.addCookies(cookies);
  }
  return ctx.newPage();
}

function parsePriceNZD(str) {
  if (!str) return 0;
  const m = str.replace(/,/g, '').match(/[\d.]+/);
  return m ? parseFloat(m[0]) : 0;
}

// ── The Warehouse ─────────────────────────────────────────────────────────────

async function scrapeTheWarehouse(browser) {
  const results = [];
  {
    const page = await newPage(browser);
    const url = 'https://www.thewarehouse.co.nz/search?q=pokemon&start=0&sz=96';
    await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 45000 });
    await page.waitForSelector('.product-tile', { timeout: 10000 }).catch(() => {});
    await page.waitForTimeout(1000);

    const cards = await page.$$eval('.product-tile', els => els.map(el => ({
      price: el.querySelector('.price')?.textContent?.trim() || '',
      url: el.querySelector('a[href*="/p/"]')?.href || '',
      findInStore: el.textContent?.includes('Find in-store') || false,
      outOfStock: el.textContent?.toLowerCase().includes('out of stock') ||
                  !!el.querySelector('.out-of-stock, .unavailable'),
    }))).catch(() => []);

    for (const c of cards) {
      if (!c.url) continue;
      const slugMatch = c.url.match(/\/p\/([^/]+)\//);
      if (!slugMatch) continue;
      const title = slugMatch[1]
        .replace(/-/g, ' ')
        .replace(/\b\w/g, ch => ch.toUpperCase())
        .replace(/\blimit \d+ per customer\b/i, '').trim();
      if (!isPokemonSealed(title)) continue;
      if (results.some(r => r.url === c.url)) continue;
      const hasOnlinePrice = parsePriceNZD(c.price) > 0 && !c.outOfStock;
      let location;
      if (hasOnlinePrice && c.findInStore) location = 'Online, In-store';
      else if (c.findInStore) location = 'In-store';
      else location = 'Online';
      results.push({
        product_name: title,
        site: 'thewarehouse',
        url: c.url,
        price_nzd: parsePriceNZD(c.price),
        in_stock: !c.outOfStock && parsePriceNZD(c.price) > 0,
        location,
      });
    }
    await page.close();
  }
  return results;
}

// ── Kmart ─────────────────────────────────────────────────────────────────────

async function scrapeKmart(browser) {
  const cookies = await loadHarCookies('kmart', 'kmart.co.nz');
  if (cookies.length === 0) {
    console.error('HAR_EXPIRED:kmart');
    return [];
  }

  const page = await newPage(browser, cookies);
  const results = [];

  await page.goto('https://www.kmart.co.nz/search?q=pokemon', {
    waitUntil: 'domcontentloaded', timeout: 30000,
  });
  await page.waitForFunction(() => !document.title.includes('Just a moment'), { timeout: 20000 }).catch(() => {});
  await page.waitForTimeout(3000);

  const cards = await page.$$eval(
    '[data-testid="product-tile"], .product-tile, [class*="ProductTile"], [class*="product-card"]',
    els => els.map(el => ({
      title: el.querySelector('h2, h3, [class*="title"], [class*="name"]')?.textContent?.trim() || '',
      price: el.querySelector('[class*="price"], [data-testid*="price"]')?.textContent?.trim() || '',
      url: el.querySelector('a')?.href || '',
      outOfStock: !!el.querySelector('[class*="OutOfStock"], [class*="out-of-stock"], [class*="unavailable"]'),
    }))
  ).catch(() => []);

  for (const c of cards) {
    if (!isPokemonSealed(c.title)) continue;
    results.push({
      product_name: c.title,
      site: 'kmart',
      url: c.url,
      price_nzd: parsePriceNZD(c.price),
      in_stock: !c.outOfStock && parsePriceNZD(c.price) > 0,
      location: 'NZ',
    });
  }

  await page.close();
  return results;
}

// ── Farmers ───────────────────────────────────────────────────────────────────

async function scrapeFarmers(browser) {
  const cookies = await loadHarCookies('farmers', 'farmers.co.nz');
  if (cookies.length === 0) {
    console.error('HAR_EXPIRED:farmers');
    return [];
  }

  const page = await newPage(browser, cookies);
  const results = [];

  await page.goto('https://www.farmers.co.nz/search?q=pokemon+booster', {
    waitUntil: 'domcontentloaded', timeout: 30000,
  });
  await page.waitForTimeout(3000);

  const cards = await page.$$eval(
    '.product-tile, [class*="product-card"], [class*="ProductCard"]',
    els => els.map(el => ({
      title: el.querySelector('h2, h3, .product-name, [class*="title"]')?.textContent?.trim() || '',
      price: el.querySelector('.price, [class*="price"]')?.textContent?.trim() || '',
      url: el.querySelector('a')?.href || '',
      outOfStock: !!el.querySelector('[class*="out-of-stock"], [class*="unavailable"], [class*="sold-out"]'),
    }))
  ).catch(() => []);

  for (const c of cards) {
    if (!isPokemonSealed(c.title)) continue;
    results.push({
      product_name: c.title,
      site: 'farmers',
      url: c.url,
      price_nzd: parsePriceNZD(c.price),
      in_stock: !c.outOfStock && parsePriceNZD(c.price) > 0,
      location: 'NZ',
    });
  }

  await page.close();
  return results;
}

// ── JB Hi-Fi ──────────────────────────────────────────────────────────────────

async function scrapeJBHiFi(browser) {
  // JB Hi-Fi is handled by the Go Algolia client — this is a no-op placeholder
  return [];
}

// ── Toys World ────────────────────────────────────────────────────────────────

async function scrapeToysWorld(browser) {
  const page = await newPage(browser);
  const results = [];

  await page.goto('https://www.toyco.co.nz/search?q=pokemon+booster', {
    waitUntil: 'domcontentloaded', timeout: 30000,
  }).catch(() => {});
  await page.waitForTimeout(3000);

  const cards = await page.$$eval(
    '.product-item, [class*="product-card"], .grid__item',
    els => els.map(el => ({
      title: el.querySelector('h2, h3, .product-item__title, [class*="title"]')?.textContent?.trim() || '',
      price: el.querySelector('.price, [class*="price"]')?.textContent?.trim() || '',
      url: el.querySelector('a')?.href || '',
      outOfStock: el.textContent?.toLowerCase().includes('sold out') || el.textContent?.toLowerCase().includes('out of stock'),
    }))
  ).catch(() => []);

  for (const c of cards) {
    if (!isPokemonSealed(c.title)) continue;
    results.push({
      product_name: c.title,
      site: 'toysworld',
      url: c.url,
      price_nzd: parsePriceNZD(c.price),
      in_stock: !c.outOfStock && parsePriceNZD(c.price) > 0,
      location: 'NZ',
    });
  }

  await page.close();
  return results;
}

// ── Mighty Ape ────────────────────────────────────────────────────────────────

async function scrapeMightyApe(browser) {
  const cookies = await loadHarCookies('mightyape', 'mightyape.co.nz');
  if (cookies.length === 0) {
    console.error('mightyape: no HAR cookies — run `pokemon-tracker capture-har --site mightyape` first');
    return [];
  }

  const page = await newPage(browser, cookies);
  const results = [];

  await page.goto('https://www.mightyape.co.nz/games/trading-card-games/pokemon/sealed-product', {
    waitUntil: 'domcontentloaded', timeout: 30000,
  });
  await page.waitForTimeout(4000);

  const blocked = await page.evaluate(() =>
    document.body?.textContent?.includes('Please enable JS') ||
    document.title?.includes('DataDome')
  );
  if (blocked) {
    console.error('HAR_EXPIRED:mightyape');
    await page.close();
    return [];
  }

  const cards = await page.$$eval(
    '.product-tile, [class*="ProductCard"], [class*="product-card"]',
    els => els.map(el => ({
      title: el.querySelector('h2, h3, [class*="title"]')?.textContent?.trim() || '',
      price: el.querySelector('[class*="price"]')?.textContent?.trim() || '',
      url: el.querySelector('a')?.href || '',
      outOfStock: !!el.querySelector('[class*="out-of-stock"], [class*="unavailable"]'),
    }))
  ).catch(() => []);

  for (const c of cards) {
    if (!c.title) continue;
    if (!isPokemonSealed(c.title)) continue;
    results.push({
      product_name: c.title,
      site: 'mightyape',
      url: c.url.startsWith('http') ? c.url : `https://www.mightyape.co.nz${c.url}`,
      price_nzd: parsePriceNZD(c.price),
      in_stock: !c.outOfStock && parsePriceNZD(c.price) > 0,
      location: 'NZ',
    });
  }

  await page.close();
  return results;
}

// ── Pokemon Center ────────────────────────────────────────────────────────────
// Pokemon Center is protected by Incapsula; we use HAR capture (same approach
// as Kmart/Farmers). Run:
//   node scrape.js capture-har pokemoncenter
// then browse through every /category/* page below before pressing Enter:
//   booster-packs  booster-box  booster-boxes  tins  collections
//   special-collections  premium-collections  theme-decks  battle-decks
//   trainer-toolkits  elite-trainer-box
// The HAR stores full HTML; we extract JSON-LD from it offline.

async function loadHarPCProducts() {
  const harFilePath = path.join(os.homedir(), '.config', 'pokemon-tracker', 'har', 'pokemoncenter.har');
  try {
    const raw = await fs.readFile(harFilePath, 'utf8');
    const har = JSON.parse(raw);
    const products = [];
    const seen = new Set();

    for (const entry of har.log.entries) {
      if (!entry.request.url.includes('pokemoncenter.com/category/')) continue;
      const content = entry.response?.content;
      if (!content?.text) continue;

      let html;
      try {
        html = content.encoding === 'base64'
          ? Buffer.from(content.text, 'base64').toString('utf8')
          : content.text;
      } catch { continue; }

      // Extract JSON-LD Product entries from the HTML
      for (const match of html.matchAll(/<script[^>]+type="application\/ld\+json"[^>]*>([\s\S]*?)<\/script>/gi)) {
        try {
          const d = JSON.parse(match[1]);
          const items = [];
          if (d['@type'] === 'ItemList' && d.itemListElement) {
            d.itemListElement.forEach(el => items.push(el.item || el));
          } else if (d['@type'] === 'Product') {
            items.push(d);
          }
          for (const it of items) {
            if (!it?.name) continue;
            const offers = it.offers || {};
            const price = offers.price || offers.lowPrice || '';
            if (!price) continue;
            if (!isPCProduct(it.name)) continue;
            if (seen.has(it.name)) continue;
            seen.add(it.name);
            products.push({
              product_name: it.name,
              site: 'pokemoncenter',
              url: it.url || it['@id'] || '',
              price_nzd: parseFloat(String(price)),
              in_stock: (offers.availability || '').indexOf('OutOfStock') === -1,
              location: 'NZ',
            });
          }
        } catch { }
      }
    }
    return products;
  } catch {
    return [];
  }
}

async function loadStaticPCPrices() {
  const staticPath = path.join(os.homedir(), '.config', 'pokemon-tracker', 'pokemoncenter-prices.json');
  try {
    const raw = await fs.readFile(staticPath, 'utf8');
    return JSON.parse(raw);
  } catch {
    return [];
  }
}

async function scrapePokemonCenter(_browser) {
  // 1. Try HAR-based extraction (most up-to-date)
  const harProducts = await loadHarPCProducts();
  if (harProducts.length > 0) {
    console.error(`  pokemoncenter: ${harProducts.length} products from HAR`);
    return harProducts;
  }

  // 2. Fall back to manually-maintained static prices file
  const staticProducts = await loadStaticPCPrices();
  if (staticProducts.length > 0) {
    console.error(`  pokemoncenter: ${staticProducts.length} products from static prices file`);
    return staticProducts;
  }

  // 3. Nothing available
  console.error('HAR_EXPIRED:pokemoncenter');
  console.error('  Run: pokemon-tracker capture-har --site pokemoncenter');
  console.error('  Or edit: ~/.config/pokemon-tracker/pokemoncenter-prices.json');
  return [];
}
