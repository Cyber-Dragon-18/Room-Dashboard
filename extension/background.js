// background.js — keeps the badge on the icon up to date:
//   the number of to-dos left today; red when a deadline is due within 24 h.
// Runs every 5 minutes, when the browser starts, and when the popup changes something.

import { getTodos, getDeadlines, today, NotConfiguredError } from './api.js';

const ACCENT = '#f2a65a';
const RED = '#e5736b';
const GREY = '#888888';

async function updateBadge() {
	try {
		const day = today();
		const [todos, deadlines] = await Promise.all([getTodos(day, day), getDeadlines()]);

		const left = todos.filter((t) => t.day === day && !t.done_at).length;
		const soon = deadlines.some(
			(d) => !d.done_at && new Date(d.due_at) - Date.now() < 24 * 3600 * 1000
		);

		await chrome.action.setBadgeText({ text: left > 0 ? String(left) : soon ? '!' : '' });
		await chrome.action.setBadgeBackgroundColor({ color: soon ? RED : ACCENT });
		await chrome.action.setTitle({
			title: `Room Dashboard — ${left} to-do${left === 1 ? '' : 's'} left today${soon ? ' · deadline within 24 h' : ''}`
		});
	} catch (e) {
		// Not set up, token revoked or server unreachable: show a small "?"
		await chrome.action.setBadgeText({ text: '?' });
		await chrome.action.setBadgeBackgroundColor({ color: GREY });
		await chrome.action.setTitle({
			title: e instanceof NotConfiguredError ? 'Room Dashboard — click to set up' : `Room Dashboard — ${e.message}`
		});
	}
}

chrome.runtime.onInstalled.addListener((details) => {
	chrome.alarms.create('badge', { periodInMinutes: 5 });
	updateBadge();
	// First install → open the options page to enter the server + token
	if (details.reason === 'install') chrome.runtime.openOptionsPage();
});

chrome.runtime.onStartup.addListener(updateBadge);

chrome.alarms.onAlarm.addListener((alarm) => {
	if (alarm.name === 'badge') updateBadge();
});

// The popup and options page send {type: "refresh"} after a change
chrome.runtime.onMessage.addListener((msg) => {
	if (msg?.type === 'refresh') updateBadge();
});
