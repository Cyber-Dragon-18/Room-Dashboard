<script lang="ts">
	import favicon from '#lib/assets/favicon.svg';
	import { page } from '$app/state';
	import type { LayoutProps } from './$types';
	import { saveToken } from '#lib/token.ts';
	import { room, loadAll } from '#lib/room.svelte.ts';
	import { tablet, startTablet } from '#lib/tablet.svelte.ts';
	import Screensaver from '#lib/Screensaver.svelte';
	import Jarvis from '#lib/Jarvis.svelte';
	import { jarvis, startJarvis, pushToTalk } from '#lib/jarvis.svelte.ts';
	import { onMount } from 'svelte';

	let { children }: LayoutProps = $props();

	// --- moved here from +page.svelte: token screen + loading ---
	let input = $state('');

	function save() {
		if (!input.trim()) return;
		saveToken(input);
		input = '';
		room.needToken = false;
		loadAll();
	}

	// Load once, whichever page you open first
	if (!room.needToken) loadAll();

	// Wake lock, screensaver, night hours, install offer, update detection
	onMount(startTablet);

	// Jarvis listens on this device only if you turned it on in Settings
	onMount(() => {
		if (jarvis.settings.enabled && !room.needToken) startJarvis();
	});

	const links = [
		{ href: '/', label: 'Home', icon: '⌂' },
		{ href: '/room', label: 'Room', icon: '💡' },
		{ href: '/planner', label: 'Planner', icon: '▦' },
		{ href: '/settings', label: 'Settings', icon: '⚙' }
	];
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

{#if room.needToken}
	<div class="login">
		<h1>Room Dashboard</h1>
		<p class="muted">Paste a device token to connect.</p>
		<form onsubmit={(e) => { e.preventDefault(); save(); }}>
			<input bind:value={input} placeholder="rd_..." autocomplete="off" />
			<button type="submit">Save</button>
		</form>
		{#if room.error}<p class="error">{room.error}</p>{/if}
	</div>
{:else}
<div class="app" class:night={tablet.night}>
	<nav>
		{#each links as link (link.href)}
			<a href={link.href} class:active={page.url.pathname === link.href}>
				<span class="icon">{link.icon}</span>
				<span class="label">{link.label}</span>
			</a>
		{/each}
		<button
			class="mic {jarvis.status}"
			title={jarvis.status === 'off' ? 'Talk to Jarvis' : `Jarvis: ${jarvis.status}`}
			onclick={pushToTalk}
		>
			🎙
		</button>
		<span class="status" class:online={room.connected} title={room.connected ? 'Live' : 'Offline'}></span>
	</nav>

	<main>
		{#if room.error}<p class="error">{room.error}</p>{/if}
		{@render children()}
	</main>
</div>

{#if tablet.updateReady}
	<button class="toast" onclick={() => location.reload()}>New version ready — tap to reload</button>
{/if}

<Jarvis />

{#if tablet.idle}
	<Screensaver />
{/if}
{/if}

<style>
	:global(:root) {
		--bg: #17130f;
		--surface: #221c17;
		--text: #f3e9dc;
		--muted: #a8998a;
		--accent: #f2a65a;
		--surface-2: #2e2620;
		--danger: #e5736b;
		--ok: #8fcf8a;
	}
	:global(body) {
		margin: 0;
		background: var(--bg);
		color: var(--text);
		font-family: 'Nunito', system-ui, sans-serif;
	}
	.app {
		display: grid;
		grid-template-columns: 96px 1fr;
		height: 100vh;
		height: 100dvh; /* phones: the real visible height */
	}
	/* Night hours: dim the whole app a bit (the screensaver is darker still) */
	.app.night {
		filter: brightness(0.6);
	}
	nav {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
		padding: 1rem 0.5rem;
		background: var(--surface);
	}
	a {
		display: grid;
		place-items: center;
		gap: 0.25rem;
		min-height: 72px;
		border-radius: 16px;
		color: var(--muted);
		text-decoration: none;
	}
	a.active {
		background: color-mix(in srgb, var(--accent) 18%, transparent);
		color: var(--accent);
	}
	.icon {
		font-size: 1.6rem;
	}
	.label {
		font-size: 0.8rem;
	}
	/* Small dot: green = live updates, red = offline (showing saved data) */
	.status {
		width: 10px;
		height: 10px;
		margin: auto auto 0.5rem;
		border-radius: 50%;
		background: var(--danger);
	}
	.status.online {
		background: var(--ok);
	}
	/* Mic button: grey = off, soft glow = listening for the wake word, bright = awake */
	.mic {
		margin: auto auto 0.5rem;
		width: 52px;
		height: 52px;
		border: none;
		border-radius: 50%;
		background: var(--surface-2);
		font-size: 1.4rem;
		cursor: pointer;
		opacity: 0.6;
	}
	.mic.listening {
		opacity: 1;
		box-shadow: 0 0 0 2px color-mix(in srgb, var(--accent) 40%, transparent);
	}
	.mic.awake,
	.mic.thinking,
	.mic.speaking {
		opacity: 1;
		background: var(--accent);
	}
	.mic.loading {
		opacity: 1;
		animation: blink 1s infinite;
	}
	@keyframes blink {
		50% {
			opacity: 0.4;
		}
	}
	.mic + .status {
		margin-top: 0;
	}
	.toast {
		position: fixed;
		bottom: 1.25rem;
		left: 50%;
		transform: translateX(-50%);
		z-index: 900;
		min-height: 52px;
		padding: 0 1.25rem;
		border: none;
		border-radius: 999px;
		background: var(--accent);
		color: #1a1410;
		font: inherit;
		font-weight: 700;
		box-shadow: 0 6px 24px #0008;
		cursor: pointer;
	}
	.login {
		max-width: 480px;
		margin: 15vh auto 0;
		padding: 0 1rem;
	}
	.login form {
		display: flex;
		gap: 0.5rem;
	}
	.login input {
		flex: 1;
		padding: 0.8rem;
		font-size: 1rem;
		border-radius: 12px;
		border: 1px solid var(--surface-2);
		background: var(--surface);
		color: var(--text);
	}
	.login button {
		min-height: 56px;
		padding: 0 1.4rem;
		border: none;
		border-radius: 16px;
		background: var(--accent);
		color: #1a1410;
		font-weight: 600;
		font-size: 1rem;
	}
	.muted {
		color: var(--muted);
	}
	.error {
		color: var(--danger);
	}
	main {
		overflow-y: auto;
		padding: 1.5rem;
	}
	/* Phone: nav becomes a bar at the bottom */
	@media (max-width: 700px) {
		.app {
			grid-template-columns: 1fr;
			grid-template-rows: 1fr auto;
		}
		nav {
			order: 2;
			flex-direction: row;
			justify-content: space-around;
			padding: 0.25rem 0.25rem calc(0.25rem + env(safe-area-inset-bottom));
		}
		nav a {
			flex: 1;
			min-height: 60px;
		}
		.status {
			position: fixed;
			top: 0.75rem;
			right: 0.75rem;
		}
		.mic {
			margin: auto 0;
			width: 48px;
			height: 48px;
			flex-shrink: 0;
		}
		main {
			padding: 1rem;
		}
	}
</style>