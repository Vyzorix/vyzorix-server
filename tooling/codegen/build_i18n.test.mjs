import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import {
  build,
  extractKeysFromSource,
  groupFor,
  parseLocaleFile,
  renderLocale,
} from './build_i18n.mjs';

const silent = { info: () => {}, error: () => {} };

function makeProject() {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-codegen-'));
  const src = path.join(root, 'apps/VyzoriX_web/src');
  fs.mkdirSync(path.join(src, 'ui'), { recursive: true });
  fs.mkdirSync(path.join(src, 'lib/i18n/locales/en'), { recursive: true });
  fs.mkdirSync(path.join(src, 'lib/i18n/locales/fr'), { recursive: true });
  fs.writeFileSync(
    path.join(src, 'ui/example.tsx'),
    `const a = t('notif.connect', { defaultValue: 'Connect' });
const b = t('notif.reconnect', { defaultValue: 'Reconnect' });
const c = t('permissions.title', { defaultValue: 'Permissions' });
`,
  );
  fs.writeFileSync(
    path.join(src, 'lib/i18n/locales/en/vyzor-common-en.ts'),
    `export const vyzorCommonEn = {
  'notif.connect': 'Connect',
} as const;
`,
  );
  fs.writeFileSync(
    path.join(src, 'lib/i18n/locales/fr/vyzor-common-fr.ts'),
    `export const vyzorCommonFr = {
  'notif.connect': 'Connexion',
} as const;
`,
  );
  fs.writeFileSync(
    path.join(src, 'lib/i18n/locales/en/vyzor-permissions-en.ts'),
    `export const permissionsEn = {
} as const;
`,
  );
  fs.writeFileSync(
    path.join(src, 'lib/i18n/locales/fr/vyzor-permissions-fr.ts'),
    `export const permissionsFr = {
} as const;
`,
  );
  return root;
}

test('parseLocaleFile tolerates the generated header', () => {
  const parsed = parseLocaleFile(`// Code generated; DO NOT EDIT.
export const vyzorCommonEn = {
  ok: 'OK',
} as const;

export type VyzorCommonKeys = keyof typeof vyzorCommonEn;
`);
  assert.equal(parsed.exportName, 'vyzorCommonEn');
  assert.deepEqual(parsed.entries, [['ok', 'OK']]);
});

test('renderLocale sorts keys and emits the type export', () => {
  const rendered = renderLocale(
    { name: 'common', typeName: () => 'VyzorCommonKeys' },
    'en',
    [
      ['z.key', 'Z'],
      ['a.key', 'A'],
    ],
    'vyzorCommonEn',
  );
  assert.ok(!rendered.startsWith('//'), 'generated files carry no comment header');
  assert.ok(rendered.startsWith('export const vyzorCommonEn = {'));
  assert.ok(rendered.indexOf("'a.key'") < rendered.indexOf("'z.key'"));
  assert.match(rendered, /export type VyzorCommonKeys = keyof typeof vyzorCommonEn;/);
});

test('extractKeysFromSource reads defaults and skips dynamic keys', () => {
  const found = extractKeysFromSource(
    `t('notif.connect', { defaultValue: 'Connect' });
t(\`dynamic.\${x}\`, { defaultValue: 'ignored' });
t('notif.plain');`,
    '/repo/src/x.tsx',
  );
  assert.equal(found.length, 2);
  assert.equal(found[0].defaultValue, 'Connect');
  assert.equal(found[1].key, 'notif.plain');
  assert.equal(found[1].defaultValue, null);
});

test('groupFor routes keys to their dictionary', () => {
  assert.equal(groupFor('permissions.title'), 'permissions');
  assert.equal(groupFor('tab.members'), 'permissions');
  assert.equal(groupFor('updates.title', 'updates'), 'updates');
  assert.equal(groupFor('notif.email'), 'common');
});

test('build seeds missing keys, preserves translations and is drift-checked', () => {
  const root = makeProject();
  const first = build({ root, write: true, log: silent });
  assert.equal(first.ok, true);

  const en = fs.readFileSync(path.join(root, 'apps/VyzoriX_web/src/lib/i18n/locales/en/vyzor-common-en.ts'), 'utf8');
  const fr = fs.readFileSync(path.join(root, 'apps/VyzoriX_web/src/lib/i18n/locales/fr/vyzor-common-fr.ts'), 'utf8');
  assert.match(en, /'notif\.reconnect': 'Reconnect'/);
  assert.match(fr, /'notif\.connect': 'Connexion'/); // existing translation wins
  assert.match(fr, /'notif\.reconnect': 'Reconnect'/); // new key seeded in English

  const permissionsEn = fs.readFileSync(
    path.join(root, 'apps/VyzoriX_web/src/lib/i18n/locales/en/vyzor-permissions-en.ts'),
    'utf8',
  );
  assert.match(permissionsEn, /'permissions\.title': 'Permissions'/);

  assert.equal(build({ root, write: false, check: true, log: silent }).ok, true);

  // A new t() call without regenerating makes the check fail.
  fs.appendFileSync(
    path.join(root, 'apps/VyzoriX_web/src/ui/example.tsx'),
    `const d = t('notif.disconnect', { defaultValue: 'Disconnect' });\n`,
  );
  const stale = build({ root, write: false, check: true, log: silent });
  assert.equal(stale.ok, false);
  assert.ok(stale.stale.length > 0);
});
