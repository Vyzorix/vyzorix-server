'use strict';

/**
 * Render marketing posters from the mobile screenshots.
 *
 *   NODE_PATH=node_modules/.pnpm/playwright@1.62.1/node_modules node marketing/render.cjs
 *
 * Each poster is a self-contained HTML file (marketing/templates/*.html) rendered
 * with Playwright at exact pixel dimensions into marketing/posters/*.png.
 */

const fs = require('node:fs');
const path = require('node:path');
const { pathToFileURL } = require('node:url');
const { chromium } = require('playwright');

const ROOT = path.resolve(__dirname, '..');
const SCREENS = process.env.SCREENS_DIR ? path.resolve(process.env.SCREENS_DIR) : path.join(__dirname, 'screens');
const TEMPLATES = path.join(__dirname, 'templates');
const POSTERS = process.env.POSTERS_DIR ? path.resolve(process.env.POSTERS_DIR) : path.join(__dirname, 'posters');
const FONTS = path.join(ROOT, 'apps/VyzoriX_web/public/fonts');
const WORDMARK = path.join(ROOT, 'apps/VyzoriX_web/public/brand/vyzorix_wordmark_dark.svg');
const SCREEN_W = Number(process.env.SCREEN_W || 1170);
const SCREEN_H = Number(process.env.SCREEN_H || 2532);

const font = (file) => pathToFileURL(path.join(FONTS, file)).href;
const img = (name) => pathToFileURL(path.join(SCREENS, `${name}.png`)).href;

const wordmark = fs.readFileSync(WORDMARK, 'utf8').slice(fs.readFileSync(WORDMARK, 'utf8').indexOf('<svg'));

function phone(name, innerW, extra = '') {
  const innerH = Math.round((innerW * SCREEN_H) / SCREEN_W);
  return `<div class="phone ${extra}" style="width:${innerW + 28}px">
    <div class="phone-screen" style="height:${innerH}px">
      <img src="${img(name)}" alt="">
    </div>
  </div>`;
}

function baseCss(width, height) {
  return `
  @font-face{font-family:'Poppins';src:url('${font('poppins-400.woff2')}') format('woff2');font-weight:400;font-style:normal}
  @font-face{font-family:'Poppins';src:url('${font('poppins-500.woff2')}') format('woff2');font-weight:500;font-style:normal}
  @font-face{font-family:'Poppins';src:url('${font('poppins-600.woff2')}') format('woff2');font-weight:600;font-style:normal}
  @font-face{font-family:'Poppins';src:url('${font('poppins-700.woff2')}') format('woff2');font-weight:700;font-style:normal}
  @font-face{font-family:'Inter';src:url('${font('inter-var.woff2')}') format('woff2');font-weight:100 900;font-style:normal}
  *{box-sizing:border-box;margin:0;padding:0}
  html,body{width:${width}px;height:${height}px;overflow:hidden}
  body{font-family:'Inter',system-ui,sans-serif;color:#f2e6ea;position:relative;
    background:
      radial-gradient(1100px 720px at 50% -8%,rgba(244,63,94,.20),transparent 62%),
      radial-gradient(900px 640px at 92% 108%,rgba(139,30,63,.42),transparent 60%),
      radial-gradient(760px 520px at 0% 102%,rgba(139,30,63,.26),transparent 60%),
      linear-gradient(180deg,#180a11 0%,#0d0509 100%);
  }
  .grid{position:absolute;inset:0;pointer-events:none;
    background-image:linear-gradient(rgba(255,255,255,.04) 1px,transparent 1px),linear-gradient(90deg,rgba(255,255,255,.04) 1px,transparent 1px);
    background-size:72px 72px;
    -webkit-mask-image:radial-gradient(circle at 50% 38%,#000 0%,transparent 72%);
    mask-image:radial-gradient(circle at 50% 38%,#000 0%,transparent 72%);}
  .glow{position:absolute;border-radius:50%;filter:blur(90px);pointer-events:none;
    background:radial-gradient(circle,rgba(244,63,94,.55) 0%,rgba(139,30,63,.18) 58%,transparent 72%);}
  .mark svg{height:44px;width:auto;display:block}
  .eyebrow{font-family:'Poppins';font-weight:600;font-size:22px;letter-spacing:.22em;text-transform:uppercase;color:#e8a0b4}
  h1{font-family:'Poppins';font-weight:700;letter-spacing:-.025em;line-height:1.02;color:#fdf5f8}
  .grad{background:linear-gradient(92deg,#fb7185 0%,#e8a0b4 55%,#f43f5e 100%);-webkit-background-clip:text;background-clip:text;color:transparent}
  .sub{font-family:'Inter';color:#c99aa8;line-height:1.5}
  .chips{display:flex;flex-wrap:wrap;gap:12px}
  .chip{font-family:'Inter';font-weight:500;font-size:20px;color:#f2e6ea;padding:10px 18px;border:1px solid rgba(242,230,234,.18);border-radius:999px;background:rgba(255,255,255,.04)}
  .pill{font-family:'Poppins';font-weight:600;font-size:18px;letter-spacing:.12em;text-transform:uppercase;color:#f2e6ea;padding:10px 18px;border-radius:999px;border:1px solid rgba(242,230,234,.18);background:rgba(255,255,255,.04)}
  .phone{position:relative;padding:14px;border-radius:66px;background:linear-gradient(150deg,#54545c 0%,#0a0a0c 42%,#1d1d23 100%);
    box-shadow:0 60px 160px rgba(0,0,0,.7),0 0 0 1px rgba(255,255,255,.10),inset 0 1px 0 rgba(255,255,255,.22);}
  .phone::after{content:'';position:absolute;inset:6px;border-radius:60px;border:1px solid rgba(255,255,255,.06);pointer-events:none}
  .phone-screen{border-radius:52px;overflow:hidden;background:#000;box-shadow:inset 0 0 0 1px rgba(255,255,255,.05)}
  .phone-screen img{display:block;width:100%;height:100%;object-fit:cover}
  .scrim{position:absolute;left:0;right:0;bottom:0;height:230px;z-index:5;pointer-events:none;
    background:linear-gradient(180deg,transparent 0%,rgba(13,5,9,.78) 58%,#0d0509 100%)}
  .foot{display:flex;align-items:center;justify-content:space-between;z-index:6}
  .url{font-family:'Poppins';font-weight:600;font-size:24px;color:#f2e6ea}
  .meta{font-family:'Inter';font-size:18px;color:#9a6f7d;letter-spacing:.14em;text-transform:uppercase}
  `;
}

function shell(width, height, body) {
  return `<!doctype html><html><head><meta charset="utf-8"><style>${baseCss(width, height)}</style></head><body>${body}</body></html>`;
}

const header = (right = '') => `<header style="position:absolute;top:84px;left:88px;right:88px;display:flex;align-items:center;justify-content:space-between">
  <div class="mark">${wordmark}</div>${right}</header>`;

// --- Story 1080x1920 ---
function story() {
  return shell(1080, 1920, `
    <div class="grid"></div>
    ${header('<span class="pill">Fleet telemetry</span>')}
    <div style="position:absolute;top:196px;left:88px;right:88px">
      <div class="eyebrow">Android device estate</div>
      <h1 style="font-size:80px;margin-top:22px">Your Android fleet.<br><span class="grad">One console.</span></h1>
      <p class="sub" style="font-size:30px;margin-top:24px;max-width:850px">Fleet health, threshold alerts and per-device trends for the phones you already own.</p>
      <div class="chips" style="margin-top:28px">
        <span class="chip">Fleet telemetry</span><span class="chip">Needs attention</span><span class="chip">Private by default</span>
      </div>
    </div>
    <div class="glow" style="width:760px;height:760px;left:160px;top:700px;opacity:.6"></div>
    <div style="position:absolute;left:50%;top:640px;transform:translateX(-50%)">${phone('telemetry-top', 500)}</div>
    <div class="scrim"></div>
    <footer class="foot" style="position:absolute;left:88px;right:88px;bottom:62px">
      <span class="url">vyzorix.com</span><span class="meta">Android · Linux · ARM64</span>
    </footer>`);
}

// --- Square 1080x1080 ---
function square() {
  return shell(1080, 1080, `
    <div class="grid"></div>
    ${header('<span class="pill">Telemetry</span>')}
    <div style="position:absolute;top:210px;left:72px;width:560px">
      <div class="eyebrow" style="font-size:19px">One console</div>
      <h1 style="font-size:78px;margin-top:20px">Every phone.<br><span class="grad">One console.</span></h1>
      <p class="sub" style="font-size:26px;margin-top:24px">Fleet health, threshold alerts and per-device trends for the Android phones you already own.</p>
      <div class="chips" style="margin-top:28px"><span class="chip" style="font-size:18px">Needs attention</span><span class="chip" style="font-size:18px">Thresholds</span></div>
    </div>
    <div class="glow" style="width:620px;height:620px;right:-60px;top:260px;opacity:.6"></div>
    <div style="position:absolute;right:-34px;top:212px">${phone('telemetry-attention', 430)}</div>
    <div class="scrim"></div>
    <footer class="foot" style="position:absolute;left:72px;right:auto;bottom:52px;gap:20px;justify-content:flex-start">
      <span class="url" style="font-size:22px">vyzorix.com</span><span class="meta" style="font-size:16px">Private by default</span>
    </footer>`);
}

// --- Open Graph 1200x630 ---
function og() {
  return shell(1200, 630, `
    <div class="grid"></div>
    ${header('')}
    <div style="position:absolute;top:170px;left:72px;width:640px">
      <div class="eyebrow" style="font-size:17px">Android device estate</div>
      <h1 style="font-size:60px;margin-top:18px">Your Android fleet,<br><span class="grad">one console.</span></h1>
      <p class="sub" style="font-size:23px;margin-top:20px;max-width:560px">Fleet telemetry, signed commands and updates — private by default.</p>
    </div>
    <div class="glow" style="width:460px;height:460px;right:30px;top:110px;opacity:.6"></div>
    <div style="position:absolute;right:78px;top:66px">${phone('telemetry-charts', 250)}</div>
    <div class="scrim"></div>
    <footer class="foot" style="position:absolute;left:72px;right:auto;bottom:54px;gap:22px;justify-content:flex-start">
      <span class="url" style="font-size:22px">vyzorix.com</span><span class="meta" style="font-size:16px">Android · Linux · ARM64</span>
    </footer>`);
}

// --- Multi-screen portrait 1080x1350 ---
function screens() {
  return shell(1080, 1350, `
    <div class="grid"></div>
    ${header('<span class="pill">Mobile console</span>')}
    <div style="position:absolute;top:168px;left:88px;right:88px;text-align:center">
      <div class="eyebrow" style="font-size:20px">Fleet telemetry</div>
      <h1 style="font-size:74px;margin-top:18px">See the whole fleet<br><span class="grad">at a glance.</span></h1>
      <p class="sub" style="font-size:25px;margin-top:20px;color:#c99aa8">Fleet health, alerts and per-device trends — in your pocket.</p>
      <div class="foot" style="justify-content:center;gap:18px;margin-top:22px">
        <span class="url" style="font-size:22px">vyzorix.com</span><span class="meta" style="font-size:16px">Android · Linux · ARM64</span>
      </div>
    </div>
    <div class="glow" style="width:900px;height:620px;left:90px;top:720px;opacity:.55"></div>
    <div style="position:absolute;left:-6px;top:648px;transform:rotate(-7deg);opacity:.96">${phone('telemetry-charts', 316)}</div>
    <div style="position:absolute;right:-6px;top:648px;transform:rotate(7deg);opacity:.96">${phone('telemetry-fleet', 316)}</div>
    <div style="position:absolute;left:50%;top:560px;transform:translateX(-50%)">${phone('telemetry-top', 380)}</div>
    <div class="scrim"></div>`);
}

const VARIANTS = [
  { name: 'poster-story-telemetry', width: 1080, height: 1920, html: story },
  { name: 'poster-square-telemetry', width: 1080, height: 1080, html: square },
  { name: 'poster-og-telemetry', width: 1200, height: 630, html: og },
  { name: 'poster-screens-telemetry', width: 1080, height: 1350, html: screens },
];

(async () => {
  fs.mkdirSync(TEMPLATES, { recursive: true });
  fs.mkdirSync(POSTERS, { recursive: true });
  const browser = await chromium.launch({
    executablePath: process.env.CHROMIUM || '/usr/bin/chromium',
    args: ['--no-sandbox', '--force-color-profile=srgb', '--hide-scrollbars'],
  });
  for (const v of VARIANTS) {
    const htmlPath = path.join(TEMPLATES, `${v.name}.html`);
    fs.writeFileSync(htmlPath, v.html());
    const zoom = process.env.TARGET_WIDTH ? Number(process.env.TARGET_WIDTH) / v.width : 1;
    const vw = Math.round(v.width * zoom);
    const vh = Math.round(v.height * zoom);
    const page = await browser.newPage({ viewport: { width: vw, height: vh }, deviceScaleFactor: 1 });
    await page.goto(pathToFileURL(htmlPath).href, { waitUntil: 'load' });
    if (zoom !== 1) await page.evaluate((z) => { document.body.style.zoom = String(z); }, zoom);
    await page.evaluate(async () => {
      await document.fonts.ready;
      await Promise.all([...document.images].map((i) => (i.complete ? 0 : new Promise((r) => { i.onload = i.onerror = r; }))));
    });
    await page.waitForTimeout(350);
    const out = path.join(POSTERS, `${v.name}.png`);
    await page.screenshot({ path: out });
    await page.close();
    console.log('wrote', path.relative(process.cwd(), out), `${vw}x${vh}`);
  }
  await browser.close();
})().catch((err) => {
  console.error('render failed:', err);
  process.exit(1);
});
