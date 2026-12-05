// push.svelte.ts — turn notifications on/off for THIS browser.
//
// Flow when you press "Turn on":
//   1. ask permission (the browser's "Allow notifications?" popup)
//   2. get the server's public VAPID key
//   3. ask the browser's push service for a subscription (endpoint + keys)
//   4. send that to our server, which stores it in push_subscriptions

import {
	getPushKey,
	savePushSubscription,
	deletePushSubscription,
	sendTestPush,
	type PushPrefs
} from './api.ts';

export const pushSupported =
	typeof window !== 'undefined' &&
	'serviceWorker' in navigator &&
	'PushManager' in window &&
	'Notification' in window;

const PREFS_KEY = 'push-prefs';

function loadPrefs(): PushPrefs {
	try {
		return { deadlines: true, events: true, morning: true, ...JSON.parse(localStorage.getItem(PREFS_KEY) ?? '{}') };
	} catch {
		return { deadlines: true, events: true, morning: true };
	}
}

export const push = $state({
	enabled: false, // this browser has a subscription
	permission: (pushSupported ? Notification.permission : 'denied') as NotificationPermission,
	prefs: loadPrefs(),
	busy: false
});

async function registration(): Promise<ServiceWorkerRegistration> {
	return navigator.serviceWorker.ready;
}

async function currentSubscription(): Promise<PushSubscription | null> {
	if (!pushSupported) return null;
	return (await registration()).pushManager.getSubscription();
}

// Check the real state (call on page load)
export async function refreshPush(): Promise<void> {
	if (!pushSupported) return;
	push.permission = Notification.permission;
	push.enabled = (await currentSubscription()) !== null;
}

// The VAPID key arrives as base64url text; the browser wants raw bytes
function keyBytes(base64url: string): Uint8Array<ArrayBuffer> {
	const padding = '='.repeat((4 - (base64url.length % 4)) % 4);
	const raw = atob((base64url + padding).replace(/-/g, '+').replace(/_/g, '/'));
	const bytes = new Uint8Array(new ArrayBuffer(raw.length));
	for (let i = 0; i < raw.length; i++) bytes[i] = raw.charCodeAt(i);
	return bytes;
}

export async function enablePush(): Promise<void> {
	push.busy = true;
	try {
		push.permission = await Notification.requestPermission();
		if (push.permission !== 'granted') {
			throw new Error('Notifications are blocked. Allow them in the browser’s site settings.');
		}
		const reg = await registration();
		let sub = await reg.pushManager.getSubscription();
		if (!sub) {
			sub = await reg.pushManager.subscribe({
				userVisibleOnly: true, // promise: every push shows a notification
				applicationServerKey: keyBytes(await getPushKey())
			});
		}
		await savePushSubscription(sub.toJSON(), push.prefs);
		push.enabled = true;
	} finally {
		push.busy = false;
	}
}

export async function disablePush(): Promise<void> {
	push.busy = true;
	try {
		const sub = await currentSubscription();
		if (sub) {
			await deletePushSubscription(sub.endpoint).catch(() => {}); // server may already have dropped it
			await sub.unsubscribe();
		}
		push.enabled = false;
	} finally {
		push.busy = false;
	}
}

// Save the checkboxes (locally + on the server)
export async function savePrefs(): Promise<void> {
	try {
		localStorage.setItem(PREFS_KEY, JSON.stringify(push.prefs));
	} catch {
		/* not important */
	}
	const sub = await currentSubscription();
	if (sub) await savePushSubscription(sub.toJSON(), push.prefs);
}

export async function testPush(): Promise<void> {
	const sub = await currentSubscription();
	if (!sub) throw new Error('Turn notifications on first.');
	await sendTestPush(sub.endpoint);
}