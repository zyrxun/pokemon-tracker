import { addExtra } from 'playwright-extra';
import { chromium as chromiumBase } from 'playwright';
import StealthPlugin from 'puppeteer-extra-plugin-stealth';
const chromium = addExtra(chromiumBase);
chromium.use(StealthPlugin());

const browser = await chromium.launch({ headless: true });
const ctx = await browser.newContext({
  userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36',
  locale: 'en-NZ',
});
const page = await ctx.newPage();

// Try toyco.co.nz (Toys World NZ brand)
await page.goto('https://www.toyco.co.nz/search?q=pokemon+booster', {
  waitUntil: 'domcontentloaded', timeout: 25000,
}).catch(() => {});
await page.waitForTimeout(2000);

const title = await page.title();
const snippet = await page.evaluate(() => document.body?.innerText?.slice(0, 200));
const counts = await page.evaluate(() => {
  return ['.product-item', '.grid__item', '[class*="product"]', 'article', '.product-tile']
    .map(s => `${s}:${document.querySelectorAll(s).length}`).join(' | ');
}).catch(() => 'error');

console.error('Title:', title);
console.error('Snippet:', snippet);
console.error('Counts:', counts);
await browser.close();
