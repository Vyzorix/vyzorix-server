'use strict';

/**
 * Capture mobile-viewport screenshots of the running Vyzorix console.
 *
 *   NODE_PATH=node_modules/.pnpm/playwright@1.62.1/node_modules node marketing/capture.cjs
 *
 * Writes PNGs to marketing/screens at 390x844 CSS px, 3x scale (1170x2532).
 */

const path = require('node:path');
const { chromium } = require('playwright');

const BASE = process.env.APP_URL || 'http://127.0.0.1:12000';
const OUT = process.env.OUTDIR ? path.resolve(process.env.OUTDIR) : path.join(__dirname, 'screens');
const EMAIL = process.env.APP_EMAIL || 'admin@vyzorix.local';
const PASSWORD = process.env.APP_PASSWORD || 'Admin#2026Local';

const VIEWPORT = { width: Number(process.env.VW || 390), height: Number(process.env.VH || 844) };
const SCALE = Number(process.env.SCALE || 3);

const CONTEXT_OPTIONS = {
  viewport: VIEWPORT,
  deviceScaleFactor: SCALE,
  isMobile: true,
  hasTouch: true,
  locale: 'en-US',
  colorScheme: 'dark',
};

async function seedConsent(context) {
  await context.addInitScript(() => {
    try {
      localStorage.setItem(
        'vyzorix-analytics-consent',
        JSON.stringify({ state: { consent: 'accepted', bannerDismissed: true }, version: 0 }),
      );
      sessionStorage.setItem('vyzorix.booted', 'true');
    } catch {
      /* ignore */
    }
  });
}

async function dismissConsent(page) {
  const accept = page.getByRole('button', { name: 'Accept', exact: true });
  if (await accept.count().catch(() => 0)) {
    await accept.first().click({ timeout: 1500 }).catch(() => {});
    await page.waitForTimeout(200);
  }
}

async function waitForConsole(page) {
  await page.waitForFunction(
    () => document.body.innerText.includes('Need attention') || document.body.innerText.includes('Estate'),
    null,
    { timeout: 25000 },
  );
  await page.waitForFunction(
    () => document.querySelectorAll('svg.recharts-surface').length > 0,
    null,
    { timeout: 25000 },
  );
  await page.waitForSelector('h1', { state: 'visible' }).catch(() => {});
  await page.waitForLoadState('networkidle').catch(() => {});
  await page.waitForTimeout(2200);
}

async function resetScroll(page) {
  await page.evaluate(() => {
    const main = document.querySelector('#pageContent');
    if (main) main.scrollTop = 0;
    window.scrollTo(0, 0);
  });
  await page.waitForTimeout(300);
}

/** Scroll the app's inner content pane so `text` sits `offset` px below the top. */
async function scrollToText(page, text, offset = 14) {
  const loc = page.getByText(text, { exact: true }).first();
  const handle = await loc.elementHandle({ timeout: 6000 }).catch(() => null);
  if (!handle) {
    console.warn('  ! not found:', text);
    return;
  }
  await handle.evaluate((node, off) => {
    const main = document.querySelector('#pageContent');
    if (!main) return;
    const top = node.getBoundingClientRect().top - main.getBoundingClientRect().top + main.scrollTop;
    main.scrollTop = Math.max(0, top - off);
  }, offset);
  await page.waitForTimeout(600);
}

async function scrollToSelector(page, selector, offset = 90) {
  await page.evaluate(({ selector, offset }) => {
    const el = document.querySelector(selector);
    const main = document.querySelector('#pageContent');
    if (!el || !main) return;
    const top = el.getBoundingClientRect().top - main.getBoundingClientRect().top + main.scrollTop;
    main.scrollTop = Math.max(0, top - offset);
  }, { selector, offset });
  await page.waitForTimeout(600);
}

async function shot(page, name) {
  const file = path.join(OUT, `${name}.png`);
  await page.screenshot({ path: file, animations: 'disabled' });
  console.log('  wrote', path.relative(process.cwd(), file));
}

async function login(context) {
  const api = context.request;
  const csrfRes = await api.get(`${BASE}/v1/auth/csrf-token`);
  const { csrf_token } = await csrfRes.json();
  const res = await api.post(`${BASE}/v1/auth/login`, {
    headers: { 'X-CSRF-Token': csrf_token, 'Content-Type': 'application/json' },
    data: { email: EMAIL, password: PASSWORD },
  });
  if (!res.ok()) throw new Error(`login failed: ${res.status()} ${await res.text()}`);
}

(async () => {
  const browser = await chromium.launch({
    executablePath: process.env.CHROMIUM || '/usr/bin/chromium',
    args: ['--no-sandbox', '--force-color-profile=srgb', '--hide-scrollbars'],
  });

  // --- Public landing (no session) ---
  const anon = await browser.newContext(CONTEXT_OPTIONS);
  await seedConsent(anon);
  const landing = await anon.newPage();
  await landing.goto(`${BASE}/`, { waitUntil: 'networkidle', timeout: 30000 });
  await dismissConsent(landing);
  await landing.waitForTimeout(700);
  console.log('landing');
  await shot(landing, 'landing-top');
  await landing.evaluate(() => window.scrollTo(0, window.innerHeight * 1.15));
  await landing.waitForTimeout(500);
  await shot(landing, 'landing-features');
  await anon.close();

  // --- Authenticated console ---
  const context = await browser.newContext(CONTEXT_OPTIONS);
  await seedConsent(context);
  await login(context);
  const page = await context.newPage();
  await page.goto(`${BASE}/app/telemetry`, { waitUntil: 'domcontentloaded', timeout: 30000 });
  await dismissConsent(page);
  await waitForConsole(page);
  await dismissConsent(page);

  await resetScroll(page);
  console.log('telemetry');
  await shot(page, 'telemetry-top');

  await scrollToText(page, 'Needs attention');
  await shot(page, 'telemetry-attention');

  await scrollToSelector(page, '[aria-label="CPU over time"]', 90);
  await shot(page, 'telemetry-charts');

  await scrollToText(page, 'Across the estate');
  await shot(page, 'telemetry-fleet');

  // Overview, for variety in posters.
  await page.goto(`${BASE}/app/overview`, { waitUntil: 'domcontentloaded', timeout: 30000 });
  await page.waitForTimeout(2500);
  await dismissConsent(page);
  await resetScroll(page);
  await shot(page, 'overview-top');

  await context.close();
  await browser.close();
  console.log('done');
})().catch((err) => {
  console.error('capture failed:', err);
  process.exit(1);
});
