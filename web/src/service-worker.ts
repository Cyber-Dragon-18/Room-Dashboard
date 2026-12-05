/// <reference no-default-lib="true"/>
/// <reference lib="esnext" />
/// <reference lib="webworker" />

// service-worker.ts — makes the app work offline.
// SvelteKit builds this file and registers it automatically.
//
// A service worker sits between the page and the network. Strategy:
//   app files (JS/CSS/icons)  → cache first: they never change (new build = new names)
//   pages (/, /planner …)     → network first, offline → the cached index.html
//   GET /api/… and weather    → network first, offline → the last answer we saw
//   everything else (POST, /ws) → untouched: changes need the server

import { self } from '$app/service-worker';
import { immutable, assets } from '$app/manifest';
import { version } from '$app/env';

const SHELL = `shell-${version}`; // a new build gets a new cache
const DATA = 'data-v1'; // last known API answers, kept across builds

const MODELS = 'models-v1'; // the Jarvis speech model (~40 MB), kept across builds

// Everything except the big Jarvis files: those are cached the first time they're used,
// so phones that never use Jarvis never download them.
const big = (p: string) => p.startsWith('models/') || p.startsWith('/models/');
const shellFiles = ['/', ...immutable.map((f) => f.path), ...assets.map((f) => f.path)].filter((p) => !big(p));

// 1. Install: download the whole app once
self.addEventListener('install', (event) => {
	event.waitUntil(
		caches
			.open(SHELL)
			.then((cache) => cache.addAll(shellFiles))
			.then(() => self.skipWaiting()) // don't wait for old tabs to close
	);
});

// 2. Activate: delete caches of older builds, take over open pages
self.addEventListener('activate', (event) => {
	event.waitUntil(
		caches
			.keys()
			.then((keys) =>
				Promise.all(keys.filter((k) => k !== SHELL && k !== DATA && k !== MODELS).map((k) => caches.delete(k)))
			)
			.then(() => self.clients.claim())
	);
});

// 3. Fetch: decide per request
self.addEventListener('fetch', (event) => {
	const req = event.request;
	if (req.method !== 'GET') return; // POST/PATCH/DELETE → straight to the server

	const url = new URL(req.url);
	const sameSite = url.origin === self.location.origin;

	if (sameSite && url.pathname.startsWith('/ws')) return;

	if ((sameSite && url.pathname.startsWith('/api/')) || url.hostname === 'api.open-meteo.com') {
		event.respondWith(networkFirst(req));
		return;
	}

	// The speech model: download once, then always from the cache (works offline too)
	if (sameSite && url.pathname.startsWith('/models/')) {
		event.respondWith(
			caches.open(MODELS).then(async (cache) => {
				const hit = await cache.match(req);
				if (hit) return hit;
				const res = await fetch(req);
				if (res.ok) cache.put(req, res.clone());
				return res;
			})
		);
		return;
	}

	if (req.mode === 'navigate') {
		// Any page of the app is the same index.html (single-page app)
		event.respondWith(fetch(req).catch(async () => (await caches.match('/')) ?? offline()));
		return;
	}

	if (sameSite) event.respondWith(cacheFirst(req));
});

async function networkFirst(req: Request): Promise<Response> {
	const cache = await caches.open(DATA);
	try {
		const res = await fetch(req);
		if (res.ok) {
			cache.put(req, res.clone()); // remember it for offline
			return res;
		}
		// 401 → the page must see it (token revoked). 5xx → server broken, try the cache.
		if (res.status < 500) return res;
		return (await cache.match(req)) ?? res;
	} catch {
		// No network at all
		return (await cache.match(req)) ?? offline();
	}
}

async function cacheFirst(req: Request): Promise<Response> {
	const hit = await caches.match(req);
	if (hit) return hit;
	const res = await fetch(req);
	if (res.ok && new URL(req.url).pathname.startsWith('/_app/immutable/')) {
		(await caches.open(SHELL)).put(req, res.clone());
	}
	return res;
}

// 4. Push: the server sent a notification (see push.go). Show it.
self.addEventListener('push', (event) => {
	let data: { title?: string; body?: string; url?: string; tag?: string } = {};
	try {
		data = event.data?.json() ?? {};
	} catch {
		data = { body: event.data?.text() };
	}
	event.waitUntil(
		self.registration.showNotification(data.title ?? 'Room Dashboard', {
			body: data.body,
			icon: '/icons/icon-192.png',
			tag: data.tag, // same tag replaces the old notification instead of stacking
			data: { url: data.url ?? '/' }
		})
	);
});

// 5. Tapping a notification: focus the open app (or open it) on the right page
self.addEventListener('notificationclick', (event) => {
	event.notification.close();
	const url: string = event.notification.data?.url ?? '/';
	event.waitUntil(
		(async () => {
			const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
			for (const w of windows) {
				await w.focus();
				await w.navigate(url).catch(() => {});
				return;
			}
			await self.clients.openWindow(url);
		})()
	);
});

function offline(): Response {
	return new Response('Offline', { status: 503, statusText: 'Offline' });
}