import { chromium } from 'playwright';

const browser = await chromium.launch({ headless: true });
const ctx = await browser.newContext({
  userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36',
  locale: 'en-NZ',
  viewport: { width: 1280, height: 900 },
});
const page = await ctx.newPage();

const site = process.argv[2] || 'thewarehouse';
const urls = {
  thewarehouse: 'https://www.thewarehouse.co.nz/search?q=pokemon+booster+box',
  kmart: 'https://www.kmart.co.nz/search?q=pokemon',
  jbhifi: 'https://www.jbhifi.co.nz/search?q=pokemon+booster',
  farmers: 'https://www.farmers.co.nz/search?q=pokemon+booster',
  mightyape: 'https://www.mightyape.co.nz/games/trading-card-games/pokemon/sealed-product',
};

await page.goto(urls[site], { waitUntil: 'domcontentloaded', timeout: 30000 });
// Wait for challenge
await page.waitForFunction(() => !document.title.includes('Just a moment'), { timeout: 15000 }).catch(() => {});
await page.waitForTimeout(3000);

const title = await page.title();
const bodySnippet = await page.evaluate(() => document.body?.innerText?.slice(0, 500));
const allClasses = await page.evaluate(() =>
  [...new Set([...document.querySelectorAll('[class]')].map(el => el.className?.split(' ')[0]).filter(Boolean))].slice(0, 30)
);

console.error('Title:', title);
console.error('Body snippet:', bodySnippet);
console.error('Top classes:', allClasses.join(', '));

// Count potential product containers
const counts = await page.evaluate(() => {
  const selectors = [
    '[data-testid*="product"]', '[class*="product-card"]', '[class*="ProductCard"]',
    '[class*="product-tile"]', '[class*="ProductTile"]', 'article', '.product-item',
    '[class*="search-result"]', '[class*="SearchResult"]',
  ];
  return selectors.map(s => `${s}: ${document.querySelectorAll(s).length}`);
});
console.error('Counts:', counts.join(' | '));

await browser.close();
