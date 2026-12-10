#!/usr/bin/env node
'use strict';

// Replays the formatter golden fixture through the committed wasm build.
//
// The Go formatter runs in two places: in the API server (remote mode) and in
// the browser worker (local mode). The worker runs the same Go source compiled
// to wasm, so this check is what proves the committed binary is that source and
// not a stale build. Every case must match byte for byte, including the SGR
// colour codes.
//
//   node tooling/wasm/check-ptyfmt-parity.cjs [--wasm PATH] [--exec PATH] [--fixture PATH]

const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const ROOT = path.resolve(__dirname, '../..');
const DEFAULTS = {
  wasm: path.join(ROOT, 'apps/VyzoriX_web/public/wasm/ptyfmt.wasm'),
  exec: path.join(ROOT, 'apps/VyzoriX_web/public/wasm/wasm_exec.js'),
  fixture: path.join(ROOT, 'apps/api/internal/terminalformat/testdata/pty_format_golden.json'),
};

function option(name, fallback) {
  const index = process.argv.indexOf(`--${name}`);
  return index >= 0 && process.argv[index + 1] ? process.argv[index + 1] : fallback;
}

function bytes(base64) {
  return new Uint8Array(Buffer.from(base64, 'base64'));
}

async function waitForApi(timeoutMs = 5000) {
  const started = Date.now();
  for (;;) {
    const api = globalThis.vyzorixPtyFormat;
    if (api) return api;
    if (Date.now() - started > timeoutMs) {
      throw new Error('the wasm did not register vyzorixPtyFormat');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function replay(api, testCase) {
  const handle = api.create(testCase.highlight !== false);
  try {
    for (const typed of testCase.typing ?? []) api.typed(handle, bytes(typed));

    const parts = [];
    for (const chunk of testCase.chunks) parts.push(api.format(handle, bytes(chunk)));
    if (testCase.flush) parts.push(api.flush(handle));

    return Buffer.concat(parts.map((part) => Buffer.from(part))).toString('base64');
  } finally {
    api.release(handle);
  }
}

async function main() {
  const wasmPath = option('wasm', DEFAULTS.wasm);
  const execPath = option('exec', DEFAULTS.exec);
  const fixturePath = option('fixture', DEFAULTS.fixture);

  vm.runInThisContext(fs.readFileSync(execPath, 'utf8'), { filename: execPath });
  if (typeof globalThis.Go !== 'function') {
    throw new Error(`${execPath} did not define the Go runtime`);
  }

  const go = new globalThis.Go();
  const { instance } = await WebAssembly.instantiate(fs.readFileSync(wasmPath), go.importObject);
  void go.run(instance);
  const api = await waitForApi();

  const fixture = JSON.parse(fs.readFileSync(fixturePath, 'utf8'));
  const failures = [];
  for (const testCase of fixture.cases) {
    const actual = replay(api, testCase);
    if (actual !== testCase.expected) failures.push({ name: testCase.name, expected: testCase.expected, actual });
  }

  if (failures.length > 0) {
    for (const failure of failures) {
      console.error(`FAIL ${failure.name}`);
      console.error(`  expected ${failure.expected}`);
      console.error(`  actual   ${failure.actual}`);
    }
    throw new Error(`${failures.length} of ${fixture.cases.length} golden cases diverged`);
  }

  console.log(`ok - ${fixture.cases.length} golden cases match ${path.relative(ROOT, wasmPath)}`);
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error instanceof Error ? error.message : error);
    process.exit(1);
  },
);
