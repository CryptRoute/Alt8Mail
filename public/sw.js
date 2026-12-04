/* Alt8Mail — offline app shell.
   API calls are always network-only; mailbox data is never cached here. */
const VERSION = "3.13.10";
// Cache generation is bumped independently of the product version so a UI
// deployment cannot be masked by an already-installed app shell.
const CACHE = `a8m-shell-${VERSION}-20261204`;
const SHELL = [
  "/",
  "/styles.css?v=3.13.10",
  "/features.css?v=3.13.10",
  "/workspace.css?v=3.13.10",
  "/cabinet-calendar.css?v=3.13.10",
  "/features-0.7.css?v=3.13.10",
  "/onboarding.css?v=3.13.10",
  "/email-ui.css?v=3.13.10",
  "/selects.css?v=3.13.10",
  "/rtl.css?v=3.13.10",
  "/vendor/qrcode.min.js",
  "/vendor/en_US.aff",
  "/vendor/en_US.dic",
  "/vendor/nspell.mjs",
  "/vendor/franc-min.mjs",
  "/spellcheck-worker.js",
  "/src/mail/spellcheck.js",
  "/app.js?v=3.13.10",
  "/boot-guard.js?v=3.13.10",
  "/sw-update.js?v=3.13.10",
  "/search.mjs",
  "/i18n.mjs",
  "/src/core/state.js",
  "/src/core/helpers.js",
  "/src/core/format.js",
  "/src/core/dom.js",
  "/src/core/api.js",
  "/src/core/toast.js",
  "/src/crypto/client-e2ee.js",
  "/src/crypto/client-smime.js",
  "/vendor/openpgp.min.mjs",
  "/vendor/forge.min.mjs",
  "/src/mail/safe-email.js",
  "/src/mail/details.js",
  "/src/mail/search.js",
  "/src/mail/folders.js",
  "/src/addons/addons.js",
  "/src/notifications/desktop.js",
  "/src/notifications/push.js",
  "/src/people/people.js",
  "/locales/manifest.json",
  "/locales/en.json",
  "/manifest.webmanifest",
  "/icons/icon-192.png",
  "/icons/icon-512.png",
  "/icons/icon-maskable-512.png",
  "/icons/apple-touch-icon.png",
  "/icons/logo-white.png"
];

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches.open(CACHE)
      .then((cache) => cache.addAll(SHELL))
      .then(() => self.skipWaiting())
  );
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches.keys()
      .then((keys) => {
        const hadOld = keys.some((key) => key !== CACHE);
        return Promise.all(keys.filter((key) => key !== CACHE).map((key) => caches.delete(key)))
          .then(() => self.clients.claim())
          .then(() => self.clients.matchAll({ type: "window" }))
          .then((clients) => {
            if (hadOld) for (const client of clients) client.postMessage({ type: "SW_UPDATED", version: VERSION });
          });
      })
  );
});

self.addEventListener("message", (event) => {
  if (event.data && event.data.type === "SKIP_WAITING") self.skipWaiting();
});

// Web Push. The server only sends a push when a message is new; if a visible
// app window is already on screen the in-app notifier owns the alert so the
// user never sees the same message twice.
self.addEventListener("push", (event) => {
  let payload = {};
  try {
    payload = event.data ? event.data.json() : {};
  } catch {
    payload = { body: event.data ? event.data.text() : "" };
  }
  const title = payload.title || "";
  const body = payload.body || "";
  if (!title) return;
  const tag = payload.tag || "a8m-new-mail";
  const target = payload.url || "/";
  event.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((clients) => {
      if (!payload.force && clients.some((client) => client.visibilityState === "visible")) return undefined;
      return self.registration.showNotification(title, {
        body,
        tag,
        icon: payload.icon || "/icons/icon-192.png",
        badge: payload.badge || "/icons/icon-192.png",
        timestamp: Number(payload.timestamp) || Date.now(),
        data: { url: target },
        renotify: Boolean(payload.force)
      }).catch(() => undefined);
    }).catch(() => undefined)
  );
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  let target = "/";
  try {
    const raw = event.notification.data && event.notification.data.url;
    if (raw) target = new URL(raw, self.location.origin).href;
  } catch {}
  event.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((clients) => {
      for (const client of clients) {
        if (!client.url.startsWith(self.location.origin)) continue;
        if ("navigate" in client) return client.navigate(target).then(() => client.focus()).catch(() => client.focus());
        return client.focus();
      }
      return self.clients.openWindow(target);
    }).catch(() => undefined)
  );
});

self.addEventListener("fetch", (event) => {
  const request = event.request;
  if (request.method !== "GET") return;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;

  // The mailbox API, auth and draft autosave are never served from cache.
  if (url.pathname.startsWith("/api/")) return;
  // The Office editor host is a dynamic capability page. It must never replace
  // the cached webmail shell or be served stale from the shell cache.
  if (url.pathname.startsWith("/office-editor")) {
    event.respondWith(fetch(request));
    return;
  }

  if (request.mode === "navigate") {
    // Public share and upload pages are not part of the webmail shell. Never
    // let one of them replace the cached `/` entry.
    if (url.pathname.startsWith("/upload/") || url.pathname.startsWith("/files/s/")) {
      event.respondWith(fetch(request));
      return;
    }
    event.respondWith(
      fetch(request, { cache: "no-store" })
        .then((response) => {
          if (response && response.ok) {
            const copy = response.clone();
            caches.open(CACHE).then((cache) => cache.put("/", copy)).catch(() => {});
          }
          return response;
        })
        .catch(() => caches.match("/").then((cached) => cached || new Response("", { status: 503, headers: { "Content-Type": "text/plain" } })))
    );
    return;
  }

  // Shell assets are network-first so a deploy is visible on the next load.
  // The cache remains the offline fallback; mailbox data never enters it.
  event.respondWith(
    fetch(request)
      .then((response) => {
        if (response && response.ok) {
          const copy = response.clone();
          caches.open(CACHE).then((cache) => cache.put(request, copy)).catch(() => {});
        }
        return response;
      })
      .catch(() => caches.match(request).then((cached) => cached || new Response("", {
        status: 503,
        headers: { "Content-Type": "text/plain" }
      })))
  );
});
