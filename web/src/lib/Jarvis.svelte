<script lang="ts">
	// Jarvis — the floating bubble: shows what you're saying and what Jarvis answers.
	import { jarvis } from '#lib/jarvis.svelte.ts';

	let visible = $derived(
		jarvis.status === 'awake' ||
			jarvis.status === 'thinking' ||
			jarvis.status === 'speaking' ||
			jarvis.reply !== '' ||
			jarvis.needsTap
	);
</script>

{#if visible}
	<div class="bubble" class:active={jarvis.status === 'awake'} role="status" aria-live="polite">
		<span class="orb {jarvis.status}"></span>
		<div class="text">
			{#if jarvis.needsTap && jarvis.status === 'listening'}
				<span class="muted">Tap anywhere to let Jarvis use the microphone.</span>
			{:else if jarvis.status === 'awake'}
				<span class="you">{jarvis.partial || 'Listening…'}</span>
			{:else}
				{#if jarvis.heard}<span class="you">“{jarvis.heard}”</span>{/if}
				{#if jarvis.status === 'thinking'}
					<span class="muted">…</span>
				{:else if jarvis.reply}
					<span class="reply">{jarvis.reply}</span>
				{/if}
			{/if}
		</div>
	</div>
{/if}

<style>
	.bubble {
		position: fixed;
		left: 50%;
		bottom: 1.5rem;
		transform: translateX(-50%);
		z-index: 950;
		display: flex;
		align-items: center;
		gap: 1rem;
		max-width: min(640px, calc(100vw - 2rem));
		padding: 0.9rem 1.4rem 0.9rem 1rem;
		border-radius: 999px;
		background: color-mix(in srgb, var(--surface) 92%, transparent);
		backdrop-filter: blur(8px);
		box-shadow: 0 10px 40px #000a;
		border: 1px solid var(--surface-2);
	}
	.bubble.active {
		border-color: var(--accent);
	}
	.text {
		display: grid;
		gap: 0.15rem;
		font-size: 1.1rem;
	}
	.you {
		color: var(--muted);
	}
	.reply {
		font-weight: 600;
	}
	.muted {
		color: var(--muted);
	}
	/* The glowing orb: calm when listening, pulsing when awake, spinning when thinking */
	.orb {
		flex-shrink: 0;
		width: 34px;
		height: 34px;
		border-radius: 50%;
		background: radial-gradient(circle at 35% 35%, #ffd9a8, var(--accent) 60%, #a85a1c);
		box-shadow: 0 0 18px color-mix(in srgb, var(--accent) 70%, transparent);
	}
	.orb.awake {
		animation: pulse 1s ease-in-out infinite;
	}
	.orb.thinking {
		animation: pulse 0.5s ease-in-out infinite;
		filter: hue-rotate(20deg);
	}
	.orb.speaking {
		animation: pulse 1.6s ease-in-out infinite;
	}
	@keyframes pulse {
		50% {
			transform: scale(1.18);
			box-shadow: 0 0 30px var(--accent);
		}
	}
</style>