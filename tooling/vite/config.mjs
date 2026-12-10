// Vite config helper for the Vyzorix apps.
//
// Wraps `defineConfig` with the things every app needs: a proxy map to the Go API,
// sourcemaps on, and the comment stripper. Plugins are passed through.
import { execFileSync } from 'node:child_process';
import { existsSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vite';

const STRIP_COMMENTS = fileURLToPath(new URL('../../scripts/strip_comments.py', import.meta.url));

/**
 * Strips comments from the app's `src` before every build.
 *
 * A plugin, not an npm pre-step, because `npx vite build` bypasses npm scripts and
 * would otherwise ship commented sources. It runs for `build` only: `vite dev`
 * must not rewrite the working tree. A failure (including the ESLint vet) fails
 * the build rather than shipping the commented file.
 */
function stripCommentsPlugin() {
  let root = process.cwd();
  let ran = false;

  return {
    name: 'vyzorix:strip-comments',
    apply: 'build',
    configResolved(config) {
      root = config.configFile ? dirname(config.configFile) : config.root;
    },
    buildStart() {
      // The TanStack Start build runs a client and a server pass; one strip is
      // enough, and a second would only repeat the ESLint vet.
      if (ran) return;
      ran = true;

      const target = join(root, 'src');
      if (!existsSync(target)) return;

      execFileSync('python3', [STRIP_COMMENTS, target], { stdio: 'inherit' });
    },
  };
}

/**
 * @param {object} config
 * @param {Record<string, string | { target: string, changeOrigin?: boolean, ws?: boolean, rewrite?: (path: string) => string }>} [config.proxy]
 * @param {import('vite').UserConfig} [config.vite]  extra Vite config (no `plugins`)
 * @param {import('vite').UserConfig['plugins']} [config.plugins]
 * @returns {import('vite').UserConfig}
 */
export function defineViteConfig(config = {}) {
  const { proxy = {}, vite: viteConfig = {}, plugins } = config;

  const proxyConfig = {};
  for (const [path, target] of Object.entries(proxy)) {
    proxyConfig[path] =
      typeof target === 'string'
        ? { target, changeOrigin: true }
        : { ...target, changeOrigin: target.changeOrigin ?? true };
  }

  return defineConfig({
    ...viteConfig,
    plugins: [stripCommentsPlugin(), ...(plugins ?? [])],
    server: {
      proxy: proxyConfig,
      ...viteConfig.server,
    },
    build: {
      sourcemap: true,
      ...viteConfig.build,
    },
  });
}
