'use strict';

const fs = require('node:fs');
const path = require('node:path');
const { pathToFileURL } = require('node:url');
const { chromium } = require('playwright');

const ROOT = __dirname;
const SCREENS = process.env.SCREENS_DIR ? path.resolve(process.env.SCREENS_DIR) : path.join(ROOT, 'screens');
const FONTS = path.join(ROOT, '..', 'apps/VyzoriX_web/public/fonts');
const LABEL = process.env.LABEL || '390×844 @3x';
const OUT_FILE = process.env.OUT || path.join(ROOT, 'contact-sheet.png');

function walk(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const p = path.join(dir, e.name);
    if (e.isDirectory()) return walk(p);
    return e.name.endsWith('.png') ? [p] : [];
  });
}

const files = walk(SCREENS).sort((a, b) => {
  const pa = a.includes('/pages/') ? 1 : 0;
  const pb = b.includes('/pages/') ? 1 : 0;
  return pa - pb || a.localeCompare(b);
});

const cards = files.map((f) => {
  const label = path.relative(SCREENS, f).replace(/\.png$/, '');
  return `<figure><img src="${pathToFileURL(f).href}" alt=""><figcaption>${label}</figcaption></figure>`;
}).join('');

const html = `<!doctype html><html><head><meta charset="utf-8"><style>
@font-face{font-family:'Inter';src:url('${pathToFileURL(path.join(FONTS,'inter-var.woff2')).href}') format('woff2');font-weight:100 900}
*{box-sizing:border-box;margin:0;padding:0}
body{width:1680px;background:#0d0509;color:#f2e6ea;font-family:'Inter',sans-serif;padding:28px}
h1{font-size:26px;font-weight:700;margin-bottom:6px}
p{color:#9a6f7d;margin-bottom:22px;font-size:15px}
.grid{display:grid;grid-template-columns:repeat(6,1fr);gap:18px}
figure{background:#1a0d14;border:1px solid rgba(242,230,234,.12);border-radius:14px;padding:8px}
img{width:100%;display:block;border-radius:8px}
figcaption{font-size:13px;color:#c99aa8;margin-top:7px;text-align:center;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
</style></head><body>
<h1>Vyzorix console — mobile pages (${LABEL})</h1>
<p>${files.length} screenshots · telemetry + landing + all primary console pages</p>
<div class="grid">${cards}</div>
</body></html>`;

(async () => {
  const htmlPath = path.join(ROOT, 'templates', 'contact-sheet.html');
  fs.writeFileSync(htmlPath, html);
  const browser = await chromium.launch({ executablePath: process.env.CHROMIUM || '/usr/bin/chromium', args: ['--no-sandbox', '--hide-scrollbars'] });
  const page = await browser.newPage({ viewport: { width: 1680, height: 1200 }, deviceScaleFactor: 1 });
  await page.goto(pathToFileURL(htmlPath).href, { waitUntil: 'load' });
  await page.evaluate(async () => {
    await document.fonts.ready;
    await Promise.all([...document.images].map((i) => (i.complete ? 0 : new Promise((r) => { i.onload = i.onerror = r; }))));
  });
  await page.waitForTimeout(300);
  await page.screenshot({ path: OUT_FILE, fullPage: true });
  await browser.close();
  console.log('wrote', path.relative(process.cwd(), OUT_FILE), `${files.length} screenshots`);
})().catch((e) => { console.error(e); process.exit(1); });
