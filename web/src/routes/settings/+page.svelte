<script lang="ts">
	// Settings — per-device options: install, tablet mode, connection.
	import { version } from '$app/env';
	import { room, disconnect } from '#lib/room.svelte.ts';
	import { clearToken } from '#lib/token.ts';
	import {
		tablet,
		saveSettings,
		install,
		isInstalled,
		wakeLockSupported
	} from '#lib/tablet.svelte.ts';
	import {
		push,
		pushSupported,
		refreshPush,
		enablePush,
		disablePush,
		savePrefs,
		testPush
	} from '#lib/push.svelte.ts';
	import { onMount } from 'svelte';
	import { getSettings, updateSettings, type AppSettings } from '#lib/api.ts';
	import { jarvis, saveJarvisSettings, startJarvis, stopJarvis } from '#lib/jarvis.svelte.ts';

	async function toggleJarvis(on: boolean) {
		jarvis.settings.enabled = on;
		saveJarvisSettings();
		if (on) await startJarvis();
		else await stopJarvis();
	}
	import { handleError } from '#lib/room.svelte.ts';

	let app = $state<AppSettings | null>(null);

	onMount(() => {
		refreshPush();
		getSettings()
			.then((v) => (app = v))
			.catch(handleError);
	});

	async function setLightAlerts(on: boolean) {
		try {
			app = await updateSettings({ light_alerts: on });
		} catch (e) {
			handleError(e);
		}
	}

	let pushMsg = $state('');
	async function pushAction(fn: () => Promise<void>, ok = '') {
		pushMsg = '';
		try {
			await fn();
			pushMsg = ok;
		} catch (e) {
			pushMsg = e instanceof Error ? e.message : String(e);
		}
	}

	const s = tablet.settings;
	const installed = isInstalled();
	const secure = window.isSecureContext; // HTTPS or localhost

	const saverOptions = [
		{ value: 0, label: 'Off' },
		{ value: 2, label: '2 min' },
		{ value: 5, label: '5 min' },
		{ value: 10, label: '10 min' },
		{ value: 30, label: '30 min' }
	];

	function fullscreen() {
		document.documentElement.requestFullscreen?.().catch(() => {});
	}

	async function checkUpdate() {
		const reg = await navigator.serviceWorker?.getRegistration();
		await reg?.update();
	}

	function forget() {
		if (!confirm('Remove the token from this device? You will need to paste it again.')) return;
		disconnect();
		clearToken();
		room.needToken = true;
	}
</script>

<h1>Settings</h1>
<p class="muted">These settings are for <b>this device only</b>.</p>

<section>
	<h2>App</h2>
	{#if installed}
		<p>✓ Installed as an app.</p>
	{:else if tablet.canInstall}
		<button class="primary" onclick={install}>Install app</button>
	{:else}
		<p class="muted">
			To install: browser menu ⋮ → <b>Add to Home screen</b> / <b>Install app</b>.
			{#if !secure}<br />⚠ Installing and offline mode need HTTPS (or localhost).{/if}
		</p>
	{/if}
	<div class="row">
		<button onclick={fullscreen}>⛶ Fullscreen now</button>
		<button onclick={checkUpdate}>Check for update</button>
		{#if tablet.updateReady}<button class="primary" onclick={() => location.reload()}>Reload to update</button>{/if}
	</div>
</section>

<section>
	<h2>Notifications</h2>
	{#if !pushSupported}
		<p class="muted">This browser can’t receive notifications{installed ? '' : ' (on iPhone, install the app first)'}.</p>
	{:else if push.permission === 'denied'}
		<p class="muted">
			Notifications are blocked for this site. Allow them in the browser’s site settings (🔒 next to the address),
			then reload.
		</p>
	{:else}
		<div class="row">
			{#if push.enabled}
				<span class="ok">✓ On for this device</span>
				<button onclick={() => pushAction(testPush, 'Sent — it should appear in a few seconds.')}>Send a test</button>
				<button class="danger" disabled={push.busy} onclick={() => pushAction(disablePush)}>Turn off</button>
			{:else}
				<button class="primary" disabled={push.busy} onclick={() => pushAction(enablePush)}>
					{push.busy ? 'Turning on…' : 'Turn on notifications'}
				</button>
			{/if}
		</div>

		<label class="toggle">
			<input type="checkbox" bind:checked={push.prefs.deadlines} onchange={() => pushAction(savePrefs)} />
			<span>Deadlines <small>24 h and 1 h before.</small></span>
		</label>
		<label class="toggle">
			<input type="checkbox" bind:checked={push.prefs.events} onchange={() => pushAction(savePrefs)} />
			<span>Events <small>15 minutes before (not all-day events).</small></span>
		</label>
		<label class="toggle">
			<input type="checkbox" bind:checked={push.prefs.morning} onchange={() => pushAction(savePrefs)} />
			<span>Morning summary <small>At 08:00: to-dos, events and the next deadline.</small></span>
		</label>
		<p class="muted small">Nothing is sent between 23:00 and 08:00.</p>
	{/if}
	{#if pushMsg}<p class="muted">{pushMsg}</p>{/if}
</section>

<section>
	<h2>Jarvis</h2>
	<p class="muted small">For this device. Speech is recognised on the device itself — audio never leaves it.</p>
	<label class="toggle">
		<input type="checkbox" checked={jarvis.settings.enabled} onchange={(e) => toggleJarvis(e.currentTarget.checked)} />
		<span>
			Listen for the wake word
			<small>
				{#if jarvis.status === 'loading'}
					Loading the speech model… (about 40 MB the first time)
				{:else if jarvis.status === 'error'}
					{jarvis.error}
				{:else if jarvis.status !== 'off'}
					Listening — say “{jarvis.settings.wake}, …”
				{:else}
					Best on the tablet. Without it, the 🎙 button still works.
				{/if}
			</small>
		</span>
	</label>

	<div class="field">
		<span>Wake word</span>
		<div class="seg">
			{#each ['jarvis', 'computer', 'assistant'] as const as w (w)}
				<button
					class:active={jarvis.settings.wake === w}
					onclick={() => {
						jarvis.settings.wake = w;
						saveJarvisSettings();
					}}>{w[0].toUpperCase() + w.slice(1)}</button
				>
			{/each}
		</div>
		<small>If “Jarvis” is rarely recognised, try “Computer”.</small>
	</div>

	<label class="toggle">
		<input type="checkbox" bind:checked={jarvis.settings.speak} onchange={saveJarvisSettings} />
		<span>Say replies out loud <small>Uses this device’s own voice.</small></span>
	</label>

	<p class="muted small">
		Try: “study mode”, “turn off the light”, “brightness fifty”, “make the light blue”, “add a to-do buy milk”,
		“remind me to call mum tomorrow”, “I finished the report”, “what’s next”, “next deadline”, “what can you do”.
	</p>
</section>

<section>
	<h2>Desk lamp alerts</h2>
	<p class="muted small">For every device (it's the server that controls the lamp).</p>
	{#if app}
		<label class="toggle">
			<input
				type="checkbox"
				checked={app.light_alerts}
				onchange={(e) => setLightAlerts(e.currentTarget.checked)}
			/>
			<span>
				Warn me with the lamp before <b>high-priority</b> deadlines
				<small>
					Amber 2 h before, red 30 min before — turns the lamp on if it's off. Afterwards it goes back to how it
					was (unless you changed it yourself). Never starts between 23:00 and 08:00.
				</small>
			</span>
		</label>
	{/if}
</section>

<section>
	<h2>Tablet mode</h2>

	<label class="toggle">
		<input type="checkbox" bind:checked={s.keepAwake} onchange={saveSettings} />
		<span>
			Keep the screen on while the app is open
			<small>
				{#if !wakeLockSupported || !secure}
					Not available here (needs HTTPS or localhost).
				{:else if tablet.awake}
					Active now.
				{:else}
					Off right now{tablet.night && s.nightMode === 'sleep' && s.keepAwake ? ' (night hours)' : ''}.
				{/if}
			</small>
		</span>
	</label>

	<label class="toggle">
		<input type="checkbox" bind:checked={s.autoFullscreen} onchange={saveSettings} />
		<span>Go fullscreen on the first tap <small>Hides the Android bars.</small></span>
	</label>

	<div class="field">
		<span>Screensaver after</span>
		<div class="seg">
			{#each saverOptions as o (o.value)}
				<button
					class:active={s.screensaverMin === o.value}
					onclick={() => {
						s.screensaverMin = o.value;
						saveSettings();
					}}>{o.label}</button
				>
			{/each}
		</div>
	</div>

	<div class="field">
		<span>Night hours</span>
		<div class="row">
			<input type="time" bind:value={s.nightStart} onchange={saveSettings} />
			<span class="muted">to</span>
			<input type="time" bind:value={s.nightEnd} onchange={saveSettings} />
			{#if tablet.night}<span class="badge">night now</span>{/if}
		</div>
	</div>

	<div class="field">
		<span>At night</span>
		<div class="seg">
			<button
				class:active={s.nightMode === 'sleep'}
				onclick={() => {
					s.nightMode = 'sleep';
					saveSettings();
				}}>Let the screen turn off</button
			>
			<button
				class:active={s.nightMode === 'clock'}
				onclick={() => {
					s.nightMode = 'clock';
					saveSettings();
				}}>Dim clock</button
			>
		</div>
	</div>
</section>

<section>
	<h2>Connection</h2>
	<p>
		Live updates: <b class:ok={room.connected} class:bad={!room.connected}>
			{room.connected ? 'connected' : 'offline — showing the last saved data'}
		</b>
	</p>
	<p class="muted">Version {version}</p>
	<button class="danger" onclick={forget}>Forget token on this device</button>
</section>

<style>
	h1 {
		margin-top: 0;
	}
	section {
		max-width: 640px;
		margin-bottom: 1rem;
		padding: 1rem 1.25rem;
		border-radius: 20px;
		background: var(--surface);
	}
	h2 {
		margin: 0 0 0.75rem;
		font-size: 1.1rem;
	}
	.muted,
	small {
		color: var(--muted);
	}
	small {
		display: block;
		font-size: 0.85rem;
	}
	.row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
	}
	button,
	input[type='time'] {
		min-height: 48px;
		padding: 0 1rem;
		border: none;
		border-radius: 14px;
		background: var(--surface-2);
		color: var(--text);
		font: inherit;
		font-weight: 600;
		cursor: pointer;
	}
	input[type='time'] {
		color-scheme: dark;
	}
	.primary {
		background: var(--accent);
		color: #1a1410;
	}
	.danger {
		color: var(--danger);
	}
	.toggle {
		display: flex;
		align-items: flex-start;
		gap: 0.75rem;
		padding: 0.5rem 0;
		cursor: pointer;
	}
	.toggle input {
		width: 26px;
		height: 26px;
		margin: 0;
		accent-color: var(--accent);
		flex-shrink: 0;
	}
	.field {
		display: grid;
		gap: 0.4rem;
		padding: 0.6rem 0;
	}
	.seg {
		display: flex;
		flex-wrap: wrap;
		gap: 4px;
		padding: 4px;
		border-radius: 16px;
		background: var(--surface-2);
		width: fit-content;
	}
	.seg button {
		background: none;
		color: var(--muted);
		min-height: 44px;
	}
	.seg .active {
		background: var(--surface);
		color: var(--text);
	}
	.badge {
		padding: 2px 10px;
		border-radius: 999px;
		background: var(--surface-2);
		color: var(--accent);
		font-size: 0.85rem;
	}
	.ok {
		color: var(--ok);
	}
	.small {
		font-size: 0.85rem;
	}
	.bad {
		color: var(--danger);
	}
</style>