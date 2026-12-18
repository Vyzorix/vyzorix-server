'use strict';

/**
 * Capture the other console pages at a mobile viewport (390x844 @3x).
 *
 *   NODE_PATH=node_modules/.pnpm/playwright@1.62.1/node_modules node marketing/capture-pages.cjs
 */

const fs = require('node:fs');
const path = require('node:path');
const { chromium } = require('playwright');

const BASE = process.env.APP_URL || 'http://127.0.0.1:12000';
const OUT = process.env.OUTDIR ? path.join(path.resolve(process.env.OUTDIR), 'pages') : path.join(__dirname, 'screens', 'pages');
const EMAIL = process.env.APP_EMAIL || 'admin@vyzorix.local';
const PASSWORD = process.env.APP_PASSWORD || 'Admin#2026Local';

const CONTEXT_OPTIONS = {
  viewport: { width: Number(process.env.VW || 390), height: Number(process.env.VH || 844) },
  deviceScaleFactor: Number(process.env.SCALE || 3),
  isMobile: true,
  hasTouch: true,
  locale: 'en-US',
  colorScheme: 'dark',
};

async function seedConsent(context) {
  await context.addInitScript(() => {
    try {
      localStorage.setItem('vyzorix-analytics-consent', JSON.stringify({ state: { consent: 'accepted', bannerDismissed: true }, version: 0 }));
    } catch { /* ignore */ }
  });
}

async function dismissConsent(page) {
  const accept = page.getByRole('button', { name: 'Accept', exact: true });
  if (await accept.count().catch(() => 0)) {
    await accept.first().click({ timeout: 1200 }).catch(() => {});
    await page.waitForTimeout(150);
  }
}

async function login(context) {
  const api = context.request;
  const { csrf_token } = await (await api.get(`${BASE}/v1/auth/csrf-token`)).json();
  const res = await api.post(`${BASE}/v1/auth/login`, {
    headers: { 'X-CSRF-Token': csrf_token, 'Content-Type': 'application/json' },
    data: { email: EMAIL, password: PASSWORD },
  });
  if (!res.ok()) throw new Error(`login failed: ${res.status()}`);
  return res.json();
}

async function resetScroll(page) {
  await page.evaluate(() => {
    const m = document.querySelector('#pageContent');
    if (m) m.scrollTop = 0;
    window.scrollTo(0, 0);
  });
}

async function capture(page, name) {
  const file = path.join(OUT, `${name}.png`);
  await page.screenshot({ path: file, animations: 'disabled' });
  const title = await page.evaluate(() => (document.querySelector('#pageContent h1, #pageContent h2')?.textContent || '').trim());
  console.log(`  ${name.padEnd(22)} ${page.url().replace(BASE, '')}  ${title ? '— ' + title.slice(0, 48) : ''}`);
}

(async () => {
  fs.mkdirSync(OUT, { recursive: true });
  const browser = await chromium.launch({
    executablePath: process.env.CHROMIUM || '/usr/bin/chromium',
    args: ['--no-sandbox', '--force-color-profile=srgb', '--hide-scrollbars'],
  });
  const context = await browser.newContext(CONTEXT_OPTIONS);
  await seedConsent(context);
  const loginInfo = await login(context);
  const org = loginInfo?.selected_organization?.id;

  let deviceId = '';
  try {
    const estate = await (await context.request.get(`${BASE}/v1/telemetry/estate`, { headers: { 'X-Organization-ID': org } })).json();
    const top = (estate.devices || []).slice().sort((a, b) => (b.risk_score || 0) - (a.risk_score || 0))[0];
    deviceId = top?.device_id || '';
  } catch { /* ignore */ }

  const routes = [
    ['devices', '/app/devices'],
    ...(deviceId ? [['device-detail', `/app/devices/${deviceId}`]] : []),
    ['apps-deployed', '/app/apps?tab=deployed'],
    ['apps-catalog', '/app/apps?tab=catalog'],
    ['apps-exposure', '/app/apps?tab=exposure'],
    ['updates', '/app/updates?tab=assets'],
    ['alerts-overview', '/app/alerts?tab=overview'],
    ['alerts-rules', '/app/alerts?tab=rules'],
    ['alerts-active', '/app/alerts?tab=active'],
    ['alerts-history', '/app/alerts?tab=history'],
    ['logs-entries', '/app/logs?tab=entries'],
    ['logs-volume', '/app/logs?tab=volume'],
    ['terminal', '/app/terminal?tab=session'],
    ['terminal-files', '/app/terminal?tab=files'],
    ['screens', '/app/launcher/screens'],
    ['permissions', '/app/permissions'],
    ['users', '/app/admin/users'],
    ['sign-in-policy', '/app/admin/sign-in-policy'],
    ['default-preferences', '/app/admin/default-preferences'],
    ['settings', '/app/settings'],
    ['marketing-meta', '/app/marketing/meta/facebook'],
    ['api-keys', '/app/api-keys?tab=keys'],
    ['api-keys-usage', '/app/api-keys?tab=usage'],
    ['profile', '/app/profile'],
    ['authentication', '/app/authentication'],
    ['notifications', '/app/notifications'],
  ];

  const page = await context.newPage();
  for (const [name, route] of routes) {
    try {
      await page.goto(`${BASE}${route}`, { waitUntil: 'domcontentloaded', timeout: 25000 });
      await dismissConsent(page);
      await page.waitForFunction(
        () => {
          const m = document.querySelector('#pageContent');
          return m && m.innerText.trim().length > 12;
        },
        null,
        { timeout: 15000 },
      ).catch(() => {});
      await page.waitForSelector('#pageContent h1, #pageContent h2', { state: 'visible', timeout: 12000 }).catch(() => {});
      await page.waitForLoadState('networkidle').catch(() => {});
      await page.waitForTimeout(2300);
      await resetScroll(page);
      await page.waitForTimeout(250);
      await capture(page, name);
    } catch (err) {
      console.log(`  ${name.padEnd(22)} FAILED: ${err.message.split('\n')[0]}`);
    }
  }

  await context.close();
  await browser.close();
  console.log('done');
})().catch((err) => {
  console.error('capture-pages failed:', err);
  process.exit(1);
});
