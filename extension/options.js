// options.js — save the server address + token, ask permission for that address, test it.
import { getConfig, getDevices } from './api.js';

const $ = (id) => document.getElementById(id);

const { server, token } = await getConfig();
$('server').value = server;
$('token').value = token;

$('form').addEventListener('submit', async (e) => {
	e.preventDefault();
	const status = $('status');
	status.className = '';
	status.textContent = 'Checking…';

	// Keep only "https://host" (no path, no trailing slash)
	let origin;
	try {
		origin = new URL($('server').value.trim()).origin;
	} catch {
		status.className = 'error';
		status.textContent = 'That doesn’t look like an address.';
		return;
	}

	// The browser asks you once: "Allow access to <your server>?"
	// (must happen right after the click, before any await that isn't the request itself)
	const granted = await chrome.permissions.request({ origins: [origin + '/*'] });
	if (!granted) {
		status.className = 'error';
		status.textContent = 'Without that permission the extension can’t reach your server.';
		return;
	}

	await chrome.storage.local.set({ server: origin, token: $('token').value.trim() });

	try {
		const devices = await getDevices();
		status.className = 'ok';
		status.textContent = `✓ Connected — ${devices.length} device${devices.length === 1 ? '' : 's'} found. You can close this tab.`;
		chrome.runtime.sendMessage({ type: 'refresh' });
	} catch (err) {
		status.className = 'error';
		status.textContent = `Saved, but the test failed: ${err.message}`;
	}
});
