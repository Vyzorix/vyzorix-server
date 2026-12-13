#!/usr/bin/env node
// Generate the in-house illustration catalog from Lucide (ISC) icon geometry.
//
// Why Lucide: it is ISC-licensed (permissive), so there is no restrictive
// license dependency. We do not ship Lucide's rendered icons; we read its
// geometric nodes and REDRAW them in our own two-tone contract:
//   96x96 display, viewBox 0 0 24 24, stroke 4px (strokeWidth 1), round caps,
//   primary = currentColor, accent = one accent shape per illustration.
//
// Output: apps/VyzoriX_web/src/lib/art/catalog.ts  (do not edit by hand)
import { writeFileSync, existsSync, readdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const root = dirname(here);
const outFile = join(root, 'apps/VyzoriX_web/src/lib/art/catalog.ts');

// ---- locate lucide-react's icon modules -----------------------------------
function findIconsDir() {
  const pnpm = join(root, 'node_modules/.pnpm');
  const dir = readdirSync(pnpm).find((d) => d.startsWith('lucide-react@'));
  if (!dir) throw new Error('lucide-react not found in node_modules/.pnpm');
  const icons = join(pnpm, dir, 'node_modules/lucide-react/dist/esm/icons');
  if (!existsSync(icons)) throw new Error('icons dir missing: ' + icons);
  return icons;
}
const iconsDir = findIconsDir();

// ---- curated catalogue (kebab-case Lucide names) --------------------------
// Grouped by intent. Anything missing is skipped and reported.
const NAMES = [
  // topics / console
  'terminal', 'square-terminal', 'keyboard', 'video', 'folder-open', 'usb',
  'container', 'shield-check', 'hourglass', 'folder', 'film', 'cloud-off',
  'lock', 'refresh-cw', 'workflow', 'activity', 'command', 'layout-dashboard',
  'users', 'key-round', 'fingerprint', 'plug', 'boxes', 'calendar-clock',
  'git-branch', 'user-cog', 'door-open', 'search', 'folder-git-2',
  'folder-search', 'inbox', 'smartphone', 'filter', 'rocket', 'gauge',
  'server', 'shield-alert', 'bell-off', 'monitor-smartphone', 'bug',
  // general UI / product
  'alarm-clock', 'alert-circle', 'alert-triangle', 'anchor', 'aperture',
  'archive', 'atom', 'award', 'bar-chart-3', 'battery', 'battery-charging',
  'bell', 'bell-ring', 'bike', 'bird', 'bluetooth', 'book', 'book-open',
  'bookmark', 'bot', 'box', 'brain', 'briefcase', 'building-2', 'cable',
  'calendar', 'calendar-days', 'camera', 'cast', 'check-circle-2',
  'check-square', 'chevron-right', 'circle-dot', 'circuit-board', 'clipboard',
  'clipboard-check', 'clipboard-list', 'clock', 'cloud', 'cloud-upload',
  'code', 'code-2', 'cog', 'coins', 'columns-3', 'compass', 'component',
  'cookie', 'cpu', 'credit-card', 'crop', 'database', 'database-backup',
  'desktop', 'devices', 'diamond', 'disc', 'dns', 'dock', 'dollar-sign',
  'download', 'droplet', 'dumbbell', 'ear', 'eye', 'eye-off', 'factory',
  'fan', 'feather', 'file', 'file-code', 'file-cog', 'file-lock',
  'file-search', 'files', 'flame', 'flashlight', 'flask-conical', 'frame',
  'gavel', 'gem', 'gift', 'glasses', 'globe', 'goal', 'graduation-cap',
  'grid-3x3', 'grip', 'hammer', 'hand', 'hard-drive', 'hash', 'headphones',
  'heart', 'heart-pulse', 'help-circle', 'hexagon', 'history', 'home',
  'image', 'image-plus', 'infinity', 'info', 'key', 'lamp', 'laptop',
  'layers', 'leaf', 'library', 'life-buoy', 'lightbulb', 'link', 'list',
  'list-checks', 'loader', 'log-in', 'log-out', 'mail', 'map', 'map-pin',
  'memory-stick', 'menu', 'merge', 'message-circle', 'message-square', 'mic',
  'microscope', 'moon', 'mountain', 'mouse-pointer', 'move', 'music',
  'navigation', 'network', 'newspaper', 'package', 'package-check',
  'package-open', 'palette', 'panel-left', 'paperclip', 'party-popper',
  'pause', 'pen-tool', 'pencil', 'percent', 'person-standing', 'phone',
  'pie-chart', 'piggy-bank', 'pill', 'pin', 'pizza', 'plane', 'plug-zap',
  'plus-circle', 'pocket', 'podcast', 'power', 'printer', 'puzzle', 'qr-code',
  'radar', 'radio', 'rainbow', 'receipt', 'recycle', 'repeat', 'router', 'rss',
  'ruler', 'satellite', 'save', 'scale', 'scan', 'school', 'scissors',
  'screen-share', 'scroll', 'send', 'server-cog', 'share-2', 'shield',
  'shield-plus', 'shopping-cart', 'shrink', 'signal', 'siren', 'skip-forward',
  'sliders-horizontal', 'smile', 'snowflake', 'sparkles', 'speaker',
  'spell-check', 'split', 'sprout', 'stack', 'star', 'stethoscope', 'sticker',
  'stop-circle', 'sun', 'syringe', 'table', 'tablet', 'tags', 'target',
  'telescope', 'thermometer', 'thumbs-up', 'ticket', 'timer', 'toggle-left',
  'toolbox', 'torch', 'train', 'trash-2', 'tree-pine', 'triangle-alert',
  'trophy', 'truck', 'tv', 'type', 'umbrella', 'unplug', 'upload', 'user',
  'user-check', 'user-plus', 'variable', 'vault', 'wallet', 'warehouse',
  'watch', 'webhook', 'wifi', 'wind', 'wrench', 'zap', 'zoom-in',
  'tower-control', 'utility-pole', 'ethernet-port', 'swatch-book',
];

const KEEP = new Set([
  'd', 'cx', 'cy', 'r', 'x', 'y', 'width', 'height', 'x1', 'y1', 'x2', 'y2',
  'rx', 'ry', 'points', 'transform', 'fillRule', 'clipRule',
]);

function toNode(tag, attrs) {
  const isFill = typeof attrs.fill === 'string' && attrs.fill !== 'none';
  const out = {};
  for (const [k, v] of Object.entries(attrs)) {
    if (KEEP.has(k)) out[k] = v;
  }
  if (isFill) {
    out.fill = 'currentColor';
  } else {
    out.fill = 'none';
    out.stroke = 'currentColor';
    out.strokeWidth = 1;
    out.strokeLinecap = 'round';
    out.strokeLinejoin = 'round';
    out.pathLength = 1;
  }
  return { tag, attrs: out, isFill };
}

function title(name) {
  return name
    .split('-')
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join(' ');
}

async function build(name) {
  const file = join(iconsDir, `${name}.js`);
  if (!existsSync(file)) return null;
  const mod = await import(pathToFileURL(file).href);
  const node = mod.__iconNode;
  if (!Array.isArray(node) || node.length === 0) return null;

  const nodes = node.map(([tag, attrs]) => toNode(tag, attrs ?? {}));
  const accentIdx = new Set();
  if (nodes.length >= 2) {
    const circles = nodes
      .map((n, i) => (n.tag === 'circle' || n.tag === 'ellipse' ? i : -1))
      .filter((i) => i >= 0);
    if (circles.length) circles.forEach((i) => accentIdx.add(i));
    else accentIdx.add(nodes.length - 1);
  }

  const primary = [];
  const accent = [];
  nodes.forEach((n, i) => {
    const attrs = { ...n.attrs };
    if (accentIdx.has(i)) {
      attrs['data-accent'] = n.isFill ? 'fill' : 'stroke';
      accent.push([n.tag, attrs]);
    } else {
      primary.push([n.tag, attrs]);
    }
  });
  if (primary.length === 0 && accent.length > 0) primary.push(accent.pop());

  return { title: title(name), primary, accent };
}

const entries = {};
const missing = [];
for (const name of NAMES) {
  if (entries[name]) continue;
  const spec = await build(name);
  if (spec) entries[name] = spec;
  else missing.push(name);
}

const header = `// GENERATED by tooling/gen-illustrations.mjs — do not edit by hand.
// Geometry derived from Lucide (https://lucide.dev), ISC licensed; redrawn into
// the Vyzorix two-tone illustration contract (96x96, stroke 4, currentColor +
// one accent shape). See lib/art/CREDITS.md.
export type IllNode = [string, Record<string, string | number>];
export interface IllustrationSpec {
  title: string;
  primary: IllNode[];
  accent: IllNode[];
}
export const ILLUSTRATIONS = {`;

const body = Object.entries(entries)
  .map(([name, spec]) => `  ${JSON.stringify(name)}: ${JSON.stringify(spec)},`)
  .join('\n');

const footer = `} satisfies Record<string, IllustrationSpec>;
export type IllustrationName = keyof typeof ILLUSTRATIONS;
export const ILLUSTRATION_NAMES = Object.keys(ILLUSTRATIONS) as IllustrationName[];
`;

writeFileSync(outFile, `${header}\n${body}\n${footer}`);
console.log(`wrote ${Object.keys(entries).length} illustrations -> ${outFile}`);
if (missing.length) console.log(`skipped ${missing.length} missing: ${missing.join(', ')}`);
