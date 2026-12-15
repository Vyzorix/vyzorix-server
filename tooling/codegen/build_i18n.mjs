#!/usr/bin/env node
// Builds the i18n dictionaries from the code.
//
// The English text is the `defaultValue` of each `t('key', { defaultValue })`
// call. This generator scans the web app and emits the locale files, the same
// way `build_schemas.py` / `swag` / `orval` emit their artifacts:
//
//   - deterministic output (keys sorted, canonical formatting),
//   - checked in,
//   - drift-gated in CI with `--check`.
//
// Existing translations are preserved: a key that already exists in a locale
// keeps its value. A key missing from a non-English locale is seeded with the
// English text so the file is complete; a human (or a separate translation
// workflow) replaces it later.
//
// Usage:
//   node tooling/codegen/build_i18n.mjs           # write the dictionaries
//   node tooling/codegen/build_i18n.mjs --check   # fail if they are stale
//
// There is no network call and no machine translation in this step.

import fs from 'node:fs';
import path from 'node:path';
import process from 'node:process';
import { pathToFileURL } from 'node:url';

const ROOT = path.resolve(import.meta.dirname, '../..');
const SRC_DIR = path.join(ROOT, 'apps/VyzoriX_web/src');
const LOCALE_DIR = path.join(SRC_DIR, 'lib/i18n/locales');
const FALLBACK_LANGUAGE = 'en';

export const GROUPS = [
  {
    name: 'common',
    exportName: (language) => `vyzorCommon${capitalize(language)}`,
    typeName: (language) => `VyzorCommonKeys`,
  },
  {
    name: 'permissions',
    exportName: (language) => `permissions${capitalize(language)}`,
  },
  {
    name: 'updates',
    exportName: (language) => `vyzorUpdates${capitalize(language)}`,
  },
];

function capitalize(value) {
  return value.charAt(0).toUpperCase() + value.slice(1);
}

function compareKeys(a, b) {
  // Code-unit order, not localeCompare: the output must be identical on every
  // machine regardless of the installed ICU data.
  if (a < b) return -1;
  if (a > b) return 1;
  return 0;
}

// ---------------------------------------------------------------- file format

const IDENTIFIER = /^[A-Za-z_$][A-Za-z0-9_$]*$/;
const ENTRY = /^\s*(?:'((?:\\.|[^'])*)'|([A-Za-z_$][A-Za-z0-9_$]*))\s*:\s*(?:'((?:\\.|[^'])*)'|"((?:\\.|[^"])*)")\s*,?\s*$/;

export function unescapeJs(value) {
  let out = '';
  for (let i = 0; i < value.length; i++) {
    const ch = value[i];
    if (ch !== '\\') {
      out += ch;
      continue;
    }
    const next = value[++i];
    switch (next) {
      case 'n':
        out += '\n';
        break;
      case 'r':
        out += '\r';
        break;
      case 't':
        out += '\t';
        break;
      default:
        out += next ?? '';
    }
  }
  return out;
}

export function escapeJs(value) {
  return value
    .replace(/\\/g, '\\\\')
    .replace(/'/g, "\\'")
    .replace(/\n/g, '\\n')
    .replace(/\r/g, '\\r')
    .replace(/\t/g, '\\t');
}

export function formatEntry(key, value) {
  const renderedKey = IDENTIFIER.test(key) ? key : `'${escapeJs(key)}'`;
  return `  ${renderedKey}: '${escapeJs(value)}',`;
}

/** Parse a locale file, tolerating the generated header. */
export function parseLocaleFile(text, file = '<locale>') {
  const header = text.match(/export const ([A-Za-z_$][\w$]*) = \{\n/);
  if (!header) throw new Error(`${file}: missing "export const <name> = {"`);
  const exportName = header[1];
  const footerAt = text.indexOf('\n} as const;');
  if (footerAt === -1) throw new Error(`${file}: missing "} as const;"`);
  const body = text.slice(header.index + header[0].length, footerAt);

  const entries = [];
  for (const line of body.split('\n')) {
    if (line.trim() === '') continue;
    const match = line.match(ENTRY);
    if (!match) throw new Error(`${file}: cannot parse locale line: ${line.trim()}`);
    const key = match[1] !== undefined ? unescapeJs(match[1]) : match[2];
    const raw = match[3] !== undefined ? match[3] : match[4];
    entries.push([key, unescapeJs(raw)]);
  }
  return { exportName, entries };
}

/** Render one locale file deterministically. */
export function renderLocale(group, language, entries, exportName) {
  const sorted = [...entries].sort(([a], [b]) => compareKeys(a, b));
  const lines = sorted.map(([key, value]) => formatEntry(key, value)).join('\n');
  const typeName = group.typeName?.(language);
  const typeExport = typeName
    ? `\nexport type ${typeName} = keyof typeof ${exportName};\n`
    : '';
  return `export const ${exportName} = {\n${lines}\n} as const;\n${typeExport}`;
}

// ------------------------------------------------------------ source scanning

function skipString(text, start) {
  const quote = text[start];
  let i = start + 1;
  while (i < text.length) {
    if (text[i] === '\\') {
      i += 2;
      continue;
    }
    if (text[i] === quote) return i;
    i++;
  }
  return text.length - 1;
}

function skipComment(text, start) {
  if (text[start + 1] === '/') {
    const end = text.indexOf('\n', start);
    return end === -1 ? text.length - 1 : end;
  }
  const end = text.indexOf('*/', start + 2);
  return end === -1 ? text.length - 1 : end + 1;
}

function findCallEnd(text, openParen) {
  let depth = 0;
  for (let i = openParen; i < text.length; i++) {
    const ch = text[i];
    if (ch === "'" || ch === '"' || ch === '`') {
      i = skipString(text, i);
      continue;
    }
    if (ch === '/' && (text[i + 1] === '/' || text[i + 1] === '*')) {
      i = skipComment(text, i);
      continue;
    }
    if (ch === '(') depth++;
    else if (ch === ')') {
      depth--;
      if (depth === 0) return i;
    }
  }
  return -1;
}

function readStringLiteral(text, start) {
  const quote = text[start];
  if (quote !== "'" && quote !== '"' && quote !== '`') return null;
  const end = skipString(text, start);
  if (end >= text.length) return null;
  const raw = text.slice(start + 1, end);
  if (quote === '`' && raw.includes('${')) return null;
  return unescapeJs(raw);
}

function readDefaultValue(callText) {
  const at = callText.search(/\bdefaultValue\s*:/);
  if (at === -1) return null;
  let i = callText.indexOf(':', at) + 1;
  while (i < callText.length && /\s/.test(callText[i])) i++;
  return readStringLiteral(callText, i);
}

function readNamespace(callText) {
  const match = callText.match(/\bns\s*:\s*(['"])([A-Za-z0-9_.-]+)\1/);
  return match ? match[2] : null;
}

/** Extract static t('key', { defaultValue }) calls from one source file. */
export function extractKeysFromSource(text, file = '<source>') {
  const found = [];
  const callStart = /(?<![\w$])t\s*\(/g;
  let match;
  while ((match = callStart.exec(text)) !== null) {
    const openParen = text.indexOf('(', match.index);
    const closeParen = findCallEnd(text, openParen);
    if (closeParen === -1) continue;
    const callText = text.slice(openParen + 1, closeParen);

    let i = 0;
    while (i < callText.length && /\s/.test(callText[i])) i++;
    const key = readStringLiteral(callText, i);
    if (key === null) continue;

    found.push({
      key,
      defaultValue: readDefaultValue(callText),
      ns: readNamespace(callText),
      file: path.relative(ROOT, file),
      line: text.slice(0, match.index).split('\n').length,
    });
    callStart.lastIndex = closeParen;
  }
  return found;
}

function walk(dir, out = []) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      if (entry.name === 'node_modules' || entry.name === 'generated-rq') continue;
      walk(full, out);
    } else if (/\.(ts|tsx)$/.test(entry.name)) {
      if (entry.name.endsWith('.test.ts') || entry.name.endsWith('.test.tsx')) continue;
      if (full.includes(`${path.sep}lib${path.sep}i18n${path.sep}`)) continue;
      out.push(full);
    }
  }
  return out;
}

export function scanProject(srcDir = SRC_DIR) {
  const usages = [];
  for (const file of walk(srcDir)) {
    usages.push(...extractKeysFromSource(fs.readFileSync(file, 'utf8'), file));
  }
  return usages;
}

/** Which dictionary file a key belongs to. */
export function groupFor(key, ns = null) {
  if (ns === 'updates') return 'updates';
  if (key.startsWith('permissions.') || key.startsWith('tab.')) return 'permissions';
  return 'common';
}

// --------------------------------------------------------------------- build

function languagesOnDisk(localeDir) {
  if (!fs.existsSync(localeDir)) return [FALLBACK_LANGUAGE];
  return fs
    .readdirSync(localeDir, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map((entry) => entry.name)
    .sort();
}

export function build({ write = true, check = false, root = ROOT, log = console } = {}) {
  const srcDir = path.join(root, 'apps/VyzoriX_web/src');
  const localeDir = path.join(root, 'apps/VyzoriX_web/src/lib/i18n/locales');
  const usages = scanProject(srcDir);

  const used = new Map();
  for (const usage of usages) {
    const current = used.get(usage.key);
    if (!current) {
      used.set(usage.key, {
        key: usage.key,
        defaultValue: usage.defaultValue,
        ns: usage.ns,
        files: [usage.file],
      });
      continue;
    }
    current.files.push(usage.file);
    if (current.defaultValue === null && usage.defaultValue !== null) {
      current.defaultValue = usage.defaultValue;
      current.ns = usage.ns;
    }
  }

  const byGroup = new Map(GROUPS.map((group) => [group.name, new Map()]));
  const errors = [];
  for (const entry of used.values()) {
    const groupName = groupFor(entry.key, entry.ns);
    if (!byGroup.has(groupName)) continue;
    if (entry.defaultValue !== null) byGroup.get(groupName).set(entry.key, entry.defaultValue);
  }

  const languages = languagesOnDisk(localeDir);
  const changes = [];
  const stale = [];
  const orphans = {};

  for (const group of GROUPS) {
    const enPath = localePathIn(localeDir, FALLBACK_LANGUAGE, group);
    const existingEn = fs.existsSync(enPath)
      ? parseLocaleFile(fs.readFileSync(enPath, 'utf8'), enPath)
      : { exportName: group.exportName(FALLBACK_LANGUAGE), entries: [] };

    const enEntries = new Map(existingEn.entries);
    for (const [key, value] of byGroup.get(group.name)) enEntries.set(key, value);

    for (const entry of used.values()) {
      if (groupFor(entry.key, entry.ns) !== group.name) continue;
      if (entry.defaultValue === null && !enEntries.has(entry.key)) {
        errors.push(`${entry.key} is used in ${entry.files[0]} but has no defaultValue to generate from`);
      }
    }

    const enRendered = renderLocale(group, FALLBACK_LANGUAGE, [...enEntries], existingEn.exportName);
    const enBefore = fs.existsSync(enPath) ? fs.readFileSync(enPath, 'utf8') : '';
    if (enRendered !== enBefore) {
      const added = [...enEntries.keys()].filter(
        (key) => !existingEn.entries.some(([existingKey]) => existingKey === key),
      );
      if (added.length > 0) {
        changes.push({ group: group.name, language: FALLBACK_LANGUAGE, added: added.sort(compareKeys) });
      }
      stale.push(enPath);
      if (write) fs.writeFileSync(enPath, enRendered);
    }

    for (const language of languages) {
      if (language === FALLBACK_LANGUAGE) continue;
      const targetPath = localePathIn(localeDir, language, group);
      const existingTarget = fs.existsSync(targetPath)
        ? parseLocaleFile(fs.readFileSync(targetPath, 'utf8'), targetPath)
        : { exportName: group.exportName(language), entries: [] };

      const targetEntries = new Map(existingTarget.entries);
      const added = [];
      for (const [key, value] of enEntries) {
        if (targetEntries.has(key)) continue;
        targetEntries.set(key, value);
        added.push(key);
      }
      const extra = [...targetEntries.keys()].filter((key) => !enEntries.has(key));
      if (extra.length > 0) {
        orphans[language] = [...(orphans[language] ?? []), ...extra.map((key) => `${group.name}:${key}`)];
      }

      const targetRendered = renderLocale(group, language, [...targetEntries], existingTarget.exportName);
      const targetBefore = fs.existsSync(targetPath) ? fs.readFileSync(targetPath, 'utf8') : '';
      if (targetRendered !== targetBefore) {
        if (added.length > 0) {
          changes.push({ group: group.name, language, added: added.sort(compareKeys) });
        }
        stale.push(targetPath);
        if (write) fs.writeFileSync(targetPath, targetRendered);
      }
    }
  }

  const unused = [];
  for (const group of GROUPS) {
    const enPath = localePathIn(localeDir, FALLBACK_LANGUAGE, group);
    if (!fs.existsSync(enPath)) continue;
    const parsed = parseLocaleFile(fs.readFileSync(enPath, 'utf8'), enPath);
    for (const [key] of parsed.entries) {
      if (!used.has(key)) unused.push(key);
    }
  }

  for (const change of changes) {
    log.info(
      `i18n: ${change.language}/${change.group}: ${write ? 'added' : 'missing'} ${change.added.length} key(s)`,
    );
  }
  if (unused.length > 0) log.info(`i18n: ${unused.length} English key(s) not referenced in source`);
  for (const [language, keys] of Object.entries(orphans)) {
    log.info(`i18n: ${language}: ${keys.length} key(s) not present in English: ${keys.join(', ')}`);
  }
  for (const error of errors) log.error(`i18n: ${error}`);

  const ok = errors.length === 0 && (!check || stale.length === 0);
  if (check && stale.length > 0) {
    log.error('i18n: dictionaries are stale; run `pnpm codegen:i18n`');
    for (const file of stale) log.error(`  ${path.relative(root, file)}`);
  }

  return { ok, changes, unused, errors, stale, orphans };
}

function localePathIn(localeDir, language, group) {
  return path.join(localeDir, language, `vyzor-${group.name}-${language}.ts`);
}

function parseArgs(argv) {
  const args = { write: true, check: false };
  for (const arg of argv) {
    if (arg === '--write') args.write = true;
    else if (arg === '--check') {
      args.check = true;
      args.write = false;
    } else if (arg === '--help' || arg === '-h') {
      console.log(fs.readFileSync(new URL(import.meta.url), 'utf8').split('\n').slice(1, 25).join('\n'));
      process.exit(0);
    } else {
      throw new Error(`unknown argument: ${arg}`);
    }
  }
  return args;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const { ok } = build(parseArgs(process.argv.slice(2)));
    process.exit(ok ? 0 : 1);
  } catch (error) {
    console.error(`i18n: ${error.message}`);
    process.exit(1);
  }
}
