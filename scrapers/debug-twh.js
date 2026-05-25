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
await page.goto('https://www.thewarehouse.co.nz/search?q=pokemon+booster+box', {
  waitUntil: 'domcontentloaded', timeout: 45000,
});
await page.waitForSelector('.product-tile', { timeout: 10000 }).catch(() => {});
await page.waitForTimeout(1000);

const cards = await page.$$eval('.product-tile', els => els.slice(0, 10).map(el => ({
  title: el.querySelector('.product-tile__link, a[title], h2, h3')?.textContent?.trim() ||
         el.querySelector('a')?.getAttribute('title') || '(no title)',
  linkTitle: el.querySelector('a')?.title || '',
  price: el.querySelector('.price')?.textContent?.trim() || '',
  url: el.querySelector('a[href*="/p/"]')?.href || '',
  allText: el.textContent?.trim().slice(0, 80),
})));

console.error('Cards found:', cards.length);
for (const c of cards) console.error(JSON.stringify(c));
await browser.close();
