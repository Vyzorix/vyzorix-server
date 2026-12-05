#!/usr/bin/env node
// Assembles the static marketing site from src/ into ../pages/.
// No dependencies: includes, CSS concatenation, JS concatenation, asset copy.

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const SRC = path.join(HERE, 'src');
const OUT = path.resolve(HERE, '../pages');

function include(html, depth = 0) {
  if (depth > 10) throw new Error('include depth exceeded');
  return html.replace(/<!--\s*include:([^\s]+)\s*-->/g, (_all, rel) => {
    const file = path.join(SRC, rel);
    if (!fs.existsSync(file)) throw new Error(`missing include: ${rel}`);
    return include(fs.readFileSync(file, 'utf8'), depth + 1);
  });
}

function concat(dir, ext, banner) {
  const root = path.join(SRC, dir);
  const files = fs.readdirSync(root).filter((f) => f.endsWith(ext)).sort();
  return files
    .map((f) => `/* ${banner}/${f} */\n${fs.readFileSync(path.join(root, f), 'utf8')}`)
    .join('\n');
}

const html = include(fs.readFileSync(path.join(SRC, 'index.html'), 'utf8'));
const css = concat('styles', '.css', 'styles');
const js = concat('scripts', '.js', 'scripts');

fs.mkdirSync(path.join(OUT, 'assets/css'), { recursive: true });
fs.mkdirSync(path.join(OUT, 'assets/js'), { recursive: true });
fs.writeFileSync(path.join(OUT, 'index.html'), html);
fs.writeFileSync(path.join(OUT, 'assets/css/site.css'), css);
fs.writeFileSync(path.join(OUT, 'assets/js/site.js'), js);
fs.cpSync(path.join(HERE, 'assets'), path.join(OUT, 'assets'), { recursive: true });

console.log(
  `marketing site: ${(html.length / 1024).toFixed(1)} KB html, ` +
    `${(css.length / 1024).toFixed(1)} KB css, ${(js.length / 1024).toFixed(1)} KB js → ${path.relative(process.cwd(), OUT)}`,
);
