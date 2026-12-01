// Minimal PWA service worker for installability and static shell caching.
// Live API responses are never served stale from cache (ADR 0003 / O-012).
const CACHE_NAME = 'hestia-shell-v2';

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(CACHE_NAME).then((cache) => cache.addAll(['/', '/manifest.webmanifest', '/logo.png', '/favicon.png']))
  );
  self.skipWaiting();
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys().then((keys) =>
      Promise.all(keys.filter((k) => k !== CACHE_NAME).map((k) => caches.delete(k)))
    )
  );
  self.clients.claim();
});

self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url);
  if (url.pathname.startsWith('/api/')) {
    return; // Always go to network for live data & auth
  }
  event.respondWith(
    fetch(event.request).catch(() => caches.match(event.request))
  );
});
