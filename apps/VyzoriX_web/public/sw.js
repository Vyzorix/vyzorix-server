const SHELL_CACHE = 'vyzorix-shell-v3';
const ASSET_CACHE = 'vyzorix-assets-v3';
const PRECACHE = [
  '/',
  '/manifest.webmanifest',
  '/favicon.ico',
  '/brand/favicon-48.png',
  '/brand/favicon-32.png',
  '/brand/apple-touch-icon.png',
  '/brand/icon-192.png',
  '/brand/icon-512.png',
  '/brand/icon-maskable-512.png',
  '/brand/vyzorix_icon_dark.svg',
  '/fonts/fonts.css',
];
const NETWORK_ONLY = ['/v1/', '/api/', '/ws', '/health', '/healthz', '/bin/', '/metrics', '/sw.js'];

function isAsset(pathname) {
  return (
    pathname.startsWith('/assets/') ||
    pathname.startsWith('/brand/') ||
    pathname.startsWith('/fonts/') ||
    pathname.startsWith('/wasm/') ||
    /\.(js|css|png|svg|gif|ico|woff2?|wasm)$/.test(pathname)
  );
}

function offlineResponse() {
  return new Response(
    '<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Offline · Vyzorix</title><style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#161616;color:#f2f2f2;font-family:system-ui,sans-serif;text-align:center;padding:24px}</style></head><body><div><h1>You are offline</h1><p>Reconnect to reach the Vyzorix console. Cached pages and data are still available.</p></div></body></html>',
    { headers: { 'Content-Type': 'text/html; charset=utf-8' } },
  );
}

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches
      .open(SHELL_CACHE)
      .then((cache) => Promise.all(PRECACHE.map((url) => cache.add(url).catch(() => undefined))))
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(
          keys
            .filter((key) => key !== SHELL_CACHE && key !== ASSET_CACHE)
            .map((key) => caches.delete(key)),
        ),
      )
      .then(() => self.clients.claim()),
  );
});

self.addEventListener('fetch', (event) => {
  const request = event.request;
  if (request.method !== 'GET') return;

  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;
  if (NETWORK_ONLY.some((prefix) => url.pathname.startsWith(prefix))) return;

  if (request.mode === 'navigate') {
    event.respondWith(
      (async () => {
        try {
          const response = await fetch(request);
          if (response.ok) {
            const cache = await caches.open(SHELL_CACHE);
            void cache.put(request, response.clone());
          }
          return response;
        } catch {
          return (await caches.match(request)) || (await caches.match('/')) || offlineResponse();
        }
      })(),
    );
    return;
  }

  if (isAsset(url.pathname)) {
    event.respondWith(
      (async () => {
        const cached = await caches.match(request);
        if (cached) return cached;
        const response = await fetch(request);
        if (response.ok) {
          const cache = await caches.open(ASSET_CACHE);
          void cache.put(request, response.clone());
        }
        return response;
      })(),
    );
    return;
  }

  event.respondWith(
    (async () => {
      try {
        return await fetch(request);
      } catch {
        return (await caches.match(request)) || Response.error();
      }
    })(),
  );
});

self.addEventListener('push', (event) => {
  let data = { title: 'Vyzorix', body: '', url: '/notifications' };
  try {
    if (event.data) data = { ...data, ...event.data.json() };
  } catch {
    if (event.data) data.body = event.data.text();
  }

  event.waitUntil(
    self.registration.showNotification(data.title, {
      body: data.body,
      data: { url: data.url },
      icon: '/brand/favicon-32.png',
      badge: '/brand/favicon-16.png',
    }),
  );
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const url = (event.notification.data && event.notification.data.url) || '/notifications';
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((clients) => {
      for (const client of clients) {
        if ('focus' in client) {
          client.navigate(url);
          return client.focus();
        }
      }
      return self.clients.openWindow(url);
    }),
  );
});
