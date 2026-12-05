#!/usr/bin/env node
// Builds the static documentation site under marketing/pages/documentation from
// the markdown in DOCUMENTATION/. It is copied verbatim to the Pages repo.
//
//   node tooling/docs-site/build_docs_site.mjs
//
// markdown-it is resolved from the pnpm store (it is already installed as a
// transitive dependency); DiceBear comes from the web app, so the illustrations
// match the provisioning guide pages.

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, '../..');
const DOCS_SRC = path.join(ROOT, 'DOCUMENTATION');
const OUT = path.join(ROOT, 'marketing/pages/documentation');
const SITE = 'https://vyzorix.github.io';

function loadMarkdownIt() {
  const require_ = createRequire(import.meta.url);
  try {
    return require_('markdown-it');
  } catch {
    const store = path.join(ROOT, 'node_modules/.pnpm');
    const entry = fs.readdirSync(store).find((name) => name.startsWith('markdown-it@'));
    if (!entry) throw new Error('markdown-it is not installed; run pnpm install first');
    return require_(path.join(store, entry, 'node_modules/markdown-it'));
  }
}

const webRequire = createRequire(path.join(ROOT, 'apps/VyzoriX_web/package.json'));
const { createAvatar } = webRequire('@dicebear/core');
const { notionists, lorelei, micah, openPeeps, personas, bottts } =
  webRequire('@dicebear/collection');

const MarkdownIt = loadMarkdownIt();

// Same styles and seeds as apps/VyzoriX_web/src/lib/avatar/empty-state-avatar.ts,
// so a docs page and a provisioning guide draw the same character.
const ILLUSTRATIONS = {
  sources: { style: notionists, seed: 'vyzorix-sources' },
  credentials: { style: lorelei, seed: 'vyzorix-credentials' },
  resources: { style: micah, seed: 'vyzorix-resources' },
  activity: { style: openPeeps, seed: 'vyzorix-activity' },
  providers: { style: personas, seed: 'vyzorix-providers' },
  overview: { style: notionists, seed: 'vyzorix-overview' },
  serviceAccounts: { style: bottts, seed: 'vyzorix-service-accounts' },
  scheduler: { style: micah, seed: 'vyzorix-scheduler' },
  browse: { style: notionists, seed: 'vyzorix-browse' },
  access: { style: lorelei, seed: 'vyzorix-access' },
  mfa: { style: micah, seed: 'vyzorix-mfa' },
  members: { style: micah, seed: 'vyzorix-members' },
};

const GROUPS = [
  {
    id: 'start',
    title: 'Start here',
    illustration: 'overview',
    docs: [
      'VYZORIX_PLATFORM_OVERVIEW',
      'VYZORIX_DOCS_INDEX',
      'README',
      'GLOSSARY',
      'VYZORIX_GLOSSARY',
      'ARCHITECTURE',
    ],
  },
  {
    id: 'deploy',
    title: 'Deploy',
    illustration: 'sources',
    docs: [
      'DEPLOY_PIPELINE',
      'MANIFEST_REFERENCE',
      'CLI_REFERENCE',
      'DEPLOY_SERVER_API',
      'DEPLOY_CREDENTIALS',
      'DEPLOY_SECRETS',
      'APP_EXPOSURE',
      'DEPLOY_BUILD',
      'DEPLOYMENT',
    ],
  },
  {
    id: 'devices',
    title: 'Devices and the container',
    illustration: 'resources',
    docs: [
      'DEVICES',
      'DEVICE_ONBOARDING',
      'APK_DISTRIBUTION',
      'DEVICE_COMMANDS_AND_SIGNING',
      'COMMAND_EXECUTION',
      'TELEMETRY_AND_EVENTS',
      'UPDATE_SYSTEM',
      'CONTAINER_FILESYSTEM',
      'CONTAINER_ANDROID_APIS',
      'CONTAINER_TERMINAL',
      'APP_RUNTIME',
    ],
  },
  {
    id: 'access',
    title: 'Accounts and access',
    illustration: 'access',
    docs: [
      'AUTHENTICATION',
      'API_KEYS',
      'ORGANIZATIONS',
      'SERVICE_ACCOUNTS',
      'AUTHORIZATION_ANALYSIS',
      'RISK_AND_CONFIRMATION',
      'AUDIT_SYSTEM',
      'LIVE_CHANNELS',
      'PROVISIONING',
      'CONFIG_VERSIONING',
    ],
  },
  {
    id: 'api',
    title: 'API and realtime',
    illustration: 'providers',
    docs: ['GRAPHQL_API', 'ERROR_CODES', 'ERROR_SYSTEM', 'REALTIME_COMMUNICATION', 'WEBSOCKET_SYSTEM'],
  },
  {
    id: 'observe',
    title: 'Observability',
    illustration: 'activity',
    docs: [
      'ALERTING',
      'CONTACT_POINTS',
      'ANNOTATIONS',
      'METRICS',
      'USAGE_STATS',
      'TRACING',
      'LOG_REDACTION',
      'CACHING',
      'BACKGROUND_WORKERS',
      'SERVICE_LIFECYCLE',
    ],
  },
  {
    id: 'ops',
    title: 'Operations',
    illustration: 'credentials',
    docs: ['SECURITY_HARDENING', 'DATABASE_MIGRATIONS', 'FEATURE_EXPANSION'],
  },
  {
    id: 'adr',
    title: 'Decisions',
    illustration: 'browse',
    docs: ['ADR_001_STRUCTURED_ERRORS', 'ADR_002_TRANSACTIONAL_MIGRATIONS', 'ADR_003_BUILD_TOOL'],
  },
];

const ILLUSTRATION_OVERRIDES = {
  GLOSSARY: 'browse',
  VYZORIX_GLOSSARY: 'browse',
  VYZORIX_DOCS_INDEX: 'browse',
  README: 'browse',
  ERROR_CODES: 'credentials',
  ERROR_SYSTEM: 'credentials',
  ARCHITECTURE: 'overview',
};

const SLUG_OVERRIDES = {
  README: 'document-index',
  ADR_001_STRUCTURED_ERRORS: 'adr-001-structured-errors',
  ADR_002_TRANSACTIONAL_MIGRATIONS: 'adr-002-transactional-migrations',
  ADR_003_BUILD_TOOL: 'adr-003-build-tool',
};

const GITHUB = 'https://github.com/Vyzorix/vyzorix-server/blob/main';
const GITHUB_ANDROID = 'https://github.com/Vyzorix/vyzorix-android/blob/main';

function slugFor(key) {
  if (SLUG_OVERRIDES[key]) return SLUG_OVERRIDES[key];
  return key.toLowerCase().replace(/_/g, '-');
}

function plainText(value) {
  const code = [];
  let text = value.replace(/`([^`]*)`/g, (_all, inner) => {
    code.push(inner);
    return `\u0000${code.length - 1}\u0000`;
  });
  text = text.replace(/\*\*/g, '').replace(/\*/g, '');
  text = text.replace(/\u0000(\d+)\u0000/g, (_all, index) => code[Number(index)]);
  return text.replace(/\s+/g, ' ').trim();
}

function titleOf(markdown, fallback) {
  const match = markdown.match(/^#\s+(.+)$/m);
  return match ? plainText(match[1]) : fallback;
}

function withoutLeadingTitle(markdown) {
  return markdown.replace(/^#\s+.+\n+/, '');
}

function firstParagraph(markdown) {
  const body = markdown
    .replace(/^---\n[\s\S]*?\n---\n/, '')
    .replace(/^#\s+.+$/m, '')
    .replace(/```[\s\S]*?```/g, '');
  for (const block of body.split(/\n\s*\n/)) {
    const line = block.trim();
    if (
      !line ||
      line.startsWith('#') ||
      line.startsWith('|') ||
      line.startsWith('>') ||
      line.startsWith('-') ||
      line.startsWith('*') ||
      /^\d+\./.test(line)
    )
      continue;
    const clean = line
      .replace(/\[([^\]]+)\]\([^)]+\)/g, '$1')
      .replace(/[*_`]/g, '')
      .replace(/\s+/g, ' ');
    if (clean.length <= 180) return clean;
    return `${clean.slice(0, 177).replace(/\s+\S*$/, '')}…`;
  }
  return '';
}

function slugifyHeading(text) {
  return text
    .toLowerCase()
    .replace(/<[^>]+>/g, '')
    .replace(/[`*~]/g, '')
    .replace(/[^\w\s-]/g, '')
    .trim()
    .replace(/\s+/g, '-')
    .replace(/-+/g, '-');
}

function escapeHtml(value) {
  return String(value)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

function readingMinutes(markdown) {
  return Math.max(1, Math.round(markdown.split(/\s+/).length / 200));
}

const DOC_KEYS = new Set(
  fs
    .readdirSync(DOCS_SRC)
    .filter((name) => name.endsWith('.md'))
    .map((name) => name.replace(/\.md$/, '')),
);

function rewriteHref(href) {
  if (!href) return href;
  if (/^(?:[a-z]+:|#|\/)/i.test(href)) return href;

  const [target, hash = ''] = href.split('#');
  const fragment = hash ? `#${hash}` : '';

  const docMatch = target.match(/^(?:\.\/)?([A-Za-z0-9_-]+)\.md$/);
  if (docMatch && DOC_KEYS.has(docMatch[1])) {
    return `/documentation/${slugFor(docMatch[1])}/${fragment}`;
  }

  if (target.startsWith('../documents/')) {
    return `${GITHUB}/${target.replace(/^\.\.\//, '')}${fragment}`;
  }
  if (target.startsWith('../')) {
    return `${GITHUB}/${target.replace(/^\.\.\//, '')}${fragment}`;
  }
  if (target.startsWith('Vyzorix-android/')) {
    return `${GITHUB_ANDROID}/${target.replace(/^Vyzorix-android\//, '')}${fragment}`;
  }
  if (target.endsWith('.md')) {
    return `${GITHUB}/DOCUMENTATION/${target.replace(/^\.\//, '')}${fragment}`;
  }
  return href;
}

const md = new MarkdownIt({ html: true, linkify: true, typographer: false });
md.renderer.rules.heading_open = (tokens, idx, options, env, self) => {
  const inline = tokens[idx + 1];
  if (inline && inline.type === 'inline') {
    tokens[idx].attrSet('id', slugifyHeading(inline.content));
  }
  return self.renderToken(tokens, idx, options);
};

function renderMarkdown(markdown) {
  const html = md.render(markdown);
  return html.replace(/href="([^"]+)"/g, (_all, href) => `href="${rewriteHref(href)}"`);
}

function headingsOf(markdown) {
  const tokens = md.parse(markdown, {});
  const out = [];
  for (let i = 0; i < tokens.length; i += 1) {
    const token = tokens[i];
    if (token.type === 'heading_open' && (token.tag === 'h2' || token.tag === 'h3')) {
      const inline = tokens[i + 1];
      const text = inline && inline.type === 'inline' ? inline.content : '';
      out.push({
        level: token.tag,
        id: slugifyHeading(text),
        text: text.replace(/[`*_~]/g, ''),
      });
    }
  }
  return out;
}

const DOC_TITLES = new Map();

function pageShell({ title, description, body, currentSlug, canonical }) {
  const groupsNav = GROUPS.map((group) => {
    const links = group.docs
      .map((key) => {
        const slug = slugFor(key);
        const active = slug === currentSlug ? ' aria-current="page"' : '';
        return `<li><a href="/documentation/${slug}/"${active}>${escapeHtml(DOC_TITLES.get(key) || key)}</a></li>`;
      })
      .join('');
    return `<div class="nav-group"><span>${escapeHtml(group.title)}</span><ul>${links}</ul></div>`;
  }).join('');

  const errorsNav = `<div class="nav-group"><span>Errors</span><ul><li><a href="/documentation/errors/"${
    currentSlug === 'errors' ? ' aria-current="page"' : ''
  }>Error codes A–Z</a></li></ul></div>`;

  return `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>${escapeHtml(title)} · Vyzorix documentation</title>
    <meta name="description" content="${escapeHtml(description)}" />
    <link rel="canonical" href="${SITE}${canonical}" />
    <link rel="icon" type="image/png" sizes="32x32" href="/assets/favicon-32.png" />
    <meta name="theme-color" content="#be123c" />
    <meta property="og:type" content="article" />
    <meta property="og:site_name" content="Vyzorix" />
    <meta property="og:title" content="${escapeHtml(title)} · Vyzorix documentation" />
    <meta property="og:description" content="${escapeHtml(description)}" />
    <meta property="og:url" content="${SITE}${canonical}" />
    <meta property="og:image" content="${SITE}/assets/og-image.png" />
    <meta name="twitter:card" content="summary_large_image" />
    <link rel="stylesheet" href="/documentation/assets/docs.css" />
  </head>
  <body>
    <header class="site-header">
      <div class="wrap header-inner">
        <a class="brand" href="/" aria-label="Vyzorix home"><img src="/assets/vyzorix_wordmark_dark.svg" alt="Vyzorix" /></a>
        <nav class="top-nav" aria-label="Primary">
          <a href="/#features">Features</a>
          <a href="/#architecture">Architecture</a>
          <a href="/documentation/" aria-current="page">Docs</a>
          <a href="https://github.com/Vyzorix">GitHub</a>
        </nav>
      </div>
    </header>
    <div class="wrap docs-layout">
      <aside class="sidebar" aria-label="Documentation">
        <a class="sidebar-home" href="/documentation/">All documentation</a>
        <div class="nav-groups">${groupsNav}${errorsNav}</div>
      </aside>
      <main class="doc-main">${body}</main>
    </div>
    <footer class="site-footer">
      <div class="wrap footer-inner">
        <span>© ${new Date().getFullYear()} Vyzorix · GPL-3.0</span>
        <nav aria-label="Footer">
          <a href="/documentation/">Documentation</a>
          <a href="https://github.com/Vyzorix/vyzorix-server">Source</a>
        </nav>
      </div>
    </footer>
  </body>
</html>
`;
}

const DOC_SUMMARIES = new Map();

function loadDocs() {
  const docs = new Map();
  for (const group of GROUPS) {
    for (const key of group.docs) {
      const file = path.join(DOCS_SRC, `${key}.md`);
      if (!fs.existsSync(file)) throw new Error(`missing doc ${file}`);
      const markdown = fs.readFileSync(file, 'utf8');
      const title = titleOf(markdown, key);
      docs.set(key, { key, group, markdown, title, slug: slugFor(key) });
      DOC_TITLES.set(key, title);
      DOC_SUMMARIES.set(key, firstParagraph(markdown));
    }
  }
  return docs;
}

function writeFile(file, contents) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, contents);
}

function renderDocPage(doc, docs) {
  const order = GROUPS.flatMap((group) => group.docs);
  const index = order.indexOf(doc.key);
  const prev = index > 0 ? docs.get(order[index - 1]) : null;
  const next = index >= 0 && index < order.length - 1 ? docs.get(order[index + 1]) : null;
  const illustration = ILLUSTRATION_OVERRIDES[doc.key] || doc.group.illustration;

  const markdownBody = withoutLeadingTitle(doc.markdown);
  const html = renderMarkdown(markdownBody);
  const toc = headingsOf(markdownBody)
    .filter((heading) => heading.level === 'h2')
    .map((heading) => `<li><a href="#${heading.id}">${escapeHtml(heading.text || heading.id)}</a></li>`)
    .join('');

  const body = `
<nav class="crumbs" aria-label="Breadcrumb">
  <a href="/documentation/">Documentation</a>
  <span>/</span>
  <span>${escapeHtml(doc.group.title)}</span>
</nav>
<header class="doc-hero">
  <img class="doc-art" src="/documentation/assets/illustrations/${illustration}.svg" alt="" aria-hidden="true" width="200" height="200" />
  <div class="doc-hero-copy">
    <h1>${escapeHtml(doc.title)}</h1>
    <p class="doc-meta">${escapeHtml(doc.group.title)} · ${readingMinutes(doc.markdown)} min read</p>
  </div>
</header>
<div class="doc-body">
  <article class="prose">${doc.key === 'ERROR_CODES' ? '<p class="callout">Looking for one code? The <a href="/documentation/errors/">error code index</a> has a page per code.</p>' : ''}${html}</article>
  ${toc ? `<aside class="toc"><span>On this page</span><ul>${toc}</ul></aside>` : ''}
</div>
<nav class="pager" aria-label="Previous and next">
  ${prev ? `<a class="pager-prev" href="/documentation/${prev.slug}/"><small>Previous</small><span>${escapeHtml(prev.title)}</span></a>` : '<span></span>'}
  ${next ? `<a class="pager-next" href="/documentation/${next.slug}/"><small>Next</small><span>${escapeHtml(next.title)}</span></a>` : '<span></span>'}
</nav>`;

  writeFile(
    path.join(OUT, doc.slug, 'index.html'),
    pageShell({
      title: doc.title,
      description: DOC_SUMMARIES.get(doc.key) || doc.title,
      body,
      currentSlug: doc.slug,
      canonical: `/documentation/${doc.slug}/`,
    }),
  );
}

function renderHub(docs) {
  const cards = GROUPS.map((group) => {
    const items = group.docs
      .map((key) => {
        const doc = docs.get(key);
        return `<a class="doc-card" href="/documentation/${doc.slug}/">
          <img src="/documentation/assets/illustrations/${ILLUSTRATION_OVERRIDES[key] || group.illustration}.svg" alt="" aria-hidden="true" width="56" height="56" />
          <span class="doc-card-copy"><strong>${escapeHtml(doc.title)}</strong><span>${escapeHtml(DOC_SUMMARIES.get(key) || '')}</span></span>
        </a>`;
      })
      .join('');
    return `<section class="doc-group" id="${group.id}">
      <div class="group-head"><h2>${escapeHtml(group.title)}</h2><span>${group.docs.length} documents</span></div>
      <div class="doc-grid">${items}</div>
    </section>`;
  }).join('');

  const body = `
<section class="hub-hero">
  <div>
    <span class="eyebrow">Documentation</span>
    <h1>Everything Vyzorix does, explained.</h1>
    <p class="lede">The platform overview, the deploy pipeline, the device container, the API, and the operational runbooks. Every page here is generated from the repository's own documentation.</p>
  </div>
  <img class="hub-art" src="/documentation/assets/illustrations/overview.svg" alt="" aria-hidden="true" width="220" height="220" />
</section>
<div class="doc-search">
  <label for="doc-filter">Filter documents</label>
  <input id="doc-filter" type="search" placeholder="Try “deploy”, “error”, “telemetry”…" autocomplete="off" />
  <p id="doc-empty" hidden>No document matches that filter.</p>
</div>
${cards}
<script>
  (function () {
    var input = document.getElementById('doc-filter');
    var empty = document.getElementById('doc-empty');
    if (!input) return;
    input.addEventListener('input', function () {
      var q = input.value.trim().toLowerCase();
      var any = false;
      document.querySelectorAll('.doc-group').forEach(function (group) {
        var shown = 0;
        group.querySelectorAll('.doc-card').forEach(function (card) {
          var hit = !q || card.textContent.toLowerCase().indexOf(q) !== -1;
          card.hidden = !hit;
          if (hit) shown++;
        });
        group.hidden = shown === 0;
        if (shown) any = true;
      });
      empty.hidden = any;
    });
  })();
</script>`;

  writeFile(
    path.join(OUT, 'index.html'),
    pageShell({
      title: 'Documentation',
      description:
        'Vyzorix documentation: the platform overview, deploy pipeline, device container, API and operational runbooks.',
      body,
      currentSlug: '',
      canonical: '/documentation/',
    }),
  );
}

function parseErrorCodes(markdown) {
  const lines = markdown.split('\n');
  const groups = [];
  const codes = [];
  let currentGroup = null;
  let currentCode = null;

  const flush = () => {
    if (currentCode) {
      currentCode.body = currentCode.body.join('\n').trim();
      codes.push(currentCode);
      currentCode = null;
    }
  };

  for (const line of lines) {
    const groupMatch = line.match(/^##\s+(.+)$/);
    if (groupMatch) {
      flush();
      currentGroup = { title: groupMatch[1].trim(), codes: [] };
      groups.push(currentGroup);
      continue;
    }
    const codeMatch = line.match(/^###\s+([A-Z][A-Z0-9_]+)(.*)$/);
    if (codeMatch) {
      flush();
      currentCode = {
        code: codeMatch[1],
        suffix: codeMatch[2].trim(),
        group: currentGroup ? currentGroup.title : 'Error codes',
        body: [],
      };
      if (currentGroup) currentGroup.codes.push(currentCode);
      continue;
    }
    if (currentCode) currentCode.body.push(line);
  }
  flush();
  return { groups, codes };
}

function renderErrorCodePages(markdown) {
  const { groups, codes } = parseErrorCodes(markdown);

  const indexBody = `
<nav class="crumbs" aria-label="Breadcrumb"><a href="/documentation/">Documentation</a><span>/</span><span>Errors</span></nav>
<header class="doc-hero">
  <img class="doc-art" src="/documentation/assets/illustrations/credentials.svg" alt="" aria-hidden="true" width="200" height="200" />
  <div class="doc-hero-copy">
    <h1>Error codes</h1>
    <p class="doc-meta">Every code the API can return, and what to do about it.</p>
  </div>
</header>
<div class="doc-body">
  <article class="prose">
    ${groups
      .map(
        (group) => `<h2>${escapeHtml(group.title)}</h2><ul class="error-index">${group.codes
          .map(
            (code) =>
              `<li><a href="/documentation/errors/${code.code}/"><code>${code.code}</code></a>${escapeHtml(code.suffix)}</li>`,
          )
          .join('')}</ul>`,
      )
      .join('')}
  </article>
</div>
<p class="pager-single"><a href="/documentation/error-codes/">Read the full error code reference</a></p>`;

  writeFile(
    path.join(OUT, 'errors', 'index.html'),
    pageShell({
      title: 'Error codes',
      description: 'Every error code the Vyzorix API can return, with the cause and the fix.',
      body: indexBody,
      currentSlug: 'errors',
      canonical: '/documentation/errors/',
    }),
  );

  for (const code of codes) {
    const rendered = renderMarkdown(code.body);
    const body = `
<nav class="crumbs" aria-label="Breadcrumb">
  <a href="/documentation/">Documentation</a><span>/</span>
  <a href="/documentation/errors/">Errors</a><span>/</span><span>${code.code}</span>
</nav>
<header class="doc-hero doc-hero-compact">
  <div class="doc-hero-copy">
    <span class="eyebrow">${escapeHtml(code.group)}</span>
    <h1><code>${code.code}</code></h1>
  </div>
</header>
<article class="prose">${rendered}</article>
<nav class="pager" aria-label="Error code navigation">
  <a class="pager-prev" href="/documentation/errors/"><small>All error codes</small><span>Error code index</span></a>
  <a class="pager-next" href="/documentation/error-codes/"><small>Reference</small><span>Full error code reference</span></a>
</nav>`;
    writeFile(
      path.join(OUT, 'errors', code.code, 'index.html'),
      pageShell({
        title: code.code,
        description: `${code.code}: ${firstParagraph(code.body) || code.group}`,
        body,
        currentSlug: 'errors',
        canonical: `/documentation/errors/${code.code}/`,
      }),
    );
  }

  return { groups, codes };
}

function buildIllustrations() {
  const dir = path.join(OUT, 'assets', 'illustrations');
  fs.mkdirSync(dir, { recursive: true });
  fs.copyFileSync(path.join(HERE, 'docs.css'), path.join(OUT, 'assets', 'docs.css'));
  for (const [kind, choice] of Object.entries(ILLUSTRATIONS)) {
    const svg = createAvatar(choice.style, { seed: choice.seed, size: 480 }).toString();
    writeFile(path.join(dir, `${kind}.svg`), svg);
  }
}

function buildSitemap(docs, codes) {
  const urls = [
    `${SITE}/`,
    `${SITE}/documentation/`,
    `${SITE}/documentation/errors/`,
    ...Array.from(docs.values()).map((doc) => `${SITE}/documentation/${doc.slug}/`),
    ...codes.map((code) => `${SITE}/documentation/errors/${code.code}/`),
  ];
  const unique = Array.from(new Set(urls));
  const xml = `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
${unique
  .map(
    (url) => `  <url>
    <loc>${url}</loc>
    <changefreq>${url === `${SITE}/` ? 'weekly' : 'monthly'}</changefreq>
    <priority>${url === `${SITE}/` ? '1.0' : url === `${SITE}/documentation/` ? '0.9' : '0.6'}</priority>
  </url>`,
  )
  .join('\n')}
</urlset>
`;
  writeFile(path.join(ROOT, 'marketing/pages/sitemap.xml'), xml);
}

function main() {
  fs.rmSync(OUT, { recursive: true, force: true });
  const docs = loadDocs();
  buildIllustrations();
  renderHub(docs);
  for (const doc of docs.values()) renderDocPage(doc, docs);
  const errorMarkdown = fs.readFileSync(path.join(DOCS_SRC, 'ERROR_CODES.md'), 'utf8');
  const { codes } = renderErrorCodePages(errorMarkdown);
  buildSitemap(docs, codes);
  console.log(
    `docs site: ${docs.size} documents, ${codes.length} error codes → ${path.relative(ROOT, OUT)}`,
  );
}

main();
