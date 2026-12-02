// tablet.svelte.ts — "tablet mode": things that only make sense on the screen
// that lives on the bookshelf. Settings are saved PER DEVICE (localStorage),
// so your phone doesn't keep its screen awake just because the tablet does.

export type TabletSettings = {
	keepAwake: boolean; // hold a screen wake lock while the app is open
	autoFullscreen: boolean; // go fullscreen on the first tap
	screensaverMin: number; // minutes without touches → screensaver (0 = off)
	nightStart: string; // "23:00"
	nightEnd: string; // "07:30"
	nightMode: 'sleep' | 'clock';
    nightDim: boolean; // at night: let the screen turn off, or show a dim clock
};

const KEY = 'tablet-settings';

const defaults: TabletSettings = {
	keepAwake: false,
	autoFullscreen: false,
	screensaverMin: 0,
	nightStart: '23:00',
	nightEnd: '07:30',
	nightMode: 'sleep',
    nightDim: true
};

function load(): TabletSettings {
	try {
		return { ...defaults, ...JSON.parse(localStorage.getItem(KEY) ?? '{}') };
	} catch {
		return { ...defaults };
	}
}

export const tablet = $state({
	settings: load(),
	awake: false, // is the wake lock held right now?
	night: false, // inside night hours?
	idle: false, // screensaver showing?
	canInstall: false, // the browser offered "install app"
	updateReady: false // a new version was installed in the background
});

export function saveSettings(): void {
	try {
		localStorage.setItem(KEY, JSON.stringify(tablet.settings));
	} catch {
		/* private mode etc. — settings just won't persist */
	}
	update();
}

// ---- Night hours ----

function minutesOf(hhmm: string): number {
	const [h, m] = hhmm.split(':').map(Number);
	return h * 60 + m;
}

// Works across midnight: 23:00 → 07:30 means "after 23:00 OR before 07:30"
export function isNight(now: Date, start: string, end: string): boolean {
	const t = now.getHours() * 60 + now.getMinutes();
	const s = minutesOf(start);
	const e = minutesOf(end);
	return s <= e ? t >= s && t < e : t >= s || t < e;
}

// ---- Wake lock (needs HTTPS or localhost) ----

let lock: WakeLockSentinel | null = null;

export const wakeLockSupported = typeof navigator !== 'undefined' && 'wakeLock' in navigator;

async function setAwake(want: boolean): Promise<void> {
	if (want && !lock && wakeLockSupported && document.visibilityState === 'visible') {
		try {
			lock = await navigator.wakeLock.request('screen');
			tablet.awake = true;
			lock.addEventListener('release', () => {
				lock = null;
				tablet.awake = false;
			});
		} catch {
			// refused (battery saver, not HTTPS…) — nothing to do
		}
	} else if (!want && lock) {
		await lock.release();
	}
}

// ---- The loop: re-check everything every 15 s and on every change ----

let lastTouch = Date.now();

function update(): void {
	const s = tablet.settings;
	const now = new Date();
	tablet.night = isNight(now, s.nightStart, s.nightEnd);

	const idleFor = (Date.now() - lastTouch) / 60_000;
	// Night + "dim clock" → the clock appears after 2 min even if the screensaver is off
	const threshold = s.screensaverMin || (tablet.night && s.nightMode === 'clock' ? 2 : 0);
	tablet.idle = threshold > 0 && idleFor >= threshold;

	// At night in "sleep" mode we let go of the lock: Android's own screen
	// timeout then turns the screen off, which is darker than any black page.
	setAwake(s.keepAwake && !(tablet.night && s.nightMode === 'sleep'));

	// A new version arrived and nobody is using the screen → just reload
	if (tablet.updateReady && tablet.idle) location.reload();
}

function touched(): void {
	lastTouch = Date.now();
	if (tablet.idle) update();
}

function fullscreenOnTap(): void {
	if (tablet.settings.autoFullscreen && !document.fullscreenElement) {
		document.documentElement.requestFullscreen?.().catch(() => {});
	}
}

// Call once from the root layout; returns the cleanup.
export function startTablet(): () => void {
	const events = ['pointerdown', 'keydown', 'wheel'] as const;
	for (const e of events) window.addEventListener(e, touched, { passive: true });
	window.addEventListener('pointerup', fullscreenOnTap);

	// The browser drops the wake lock when the app is hidden; take it back on return
	const onVisible = () => {
		if (document.visibilityState === 'visible') {
			lastTouch = Date.now();
			update();
		}
	};
	document.addEventListener('visibilitychange', onVisible);

	// "Install app" offer (Chrome/Android). Keep it for the Settings button.
	const onInstallable = (e: Event) => {
		e.preventDefault();
		installEvent = e as BeforeInstallPromptEvent;
		tablet.canInstall = true;
	};
	window.addEventListener('beforeinstallprompt', onInstallable);

	// A new service worker took over → new version is running in the background.
	// (Ignore the very first install: then there was no controller before.)
	const hadController = !!navigator.serviceWorker?.controller;
	const onNewVersion = () => {
		if (hadController) tablet.updateReady = true;
	};
	navigator.serviceWorker?.addEventListener('controllerchange', onNewVersion);

	update();
	const timer = setInterval(update, 15_000);

	return () => {
		for (const e of events) window.removeEventListener(e, touched);
		window.removeEventListener('pointerup', fullscreenOnTap);
		document.removeEventListener('visibilitychange', onVisible);
		window.removeEventListener('beforeinstallprompt', onInstallable);
		navigator.serviceWorker?.removeEventListener('controllerchange', onNewVersion);
		clearInterval(timer);
		setAwake(false);
	};
}

export function wake(): void {
	lastTouch = Date.now();
	update();
}

// ---- Install button ----

// Not in TypeScript's built-in types yet
interface BeforeInstallPromptEvent extends Event {
	prompt(): Promise<void>;
	userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

let installEvent: BeforeInstallPromptEvent | null = null;

export async function install(): Promise<void> {
	if (!installEvent) return;
	await installEvent.prompt();
	await installEvent.userChoice;
	installEvent = null;
	tablet.canInstall = false;
}

export const isInstalled = () =>
	typeof window !== 'undefined' && window.matchMedia('(display-mode: standalone), (display-mode: fullscreen)').matches;