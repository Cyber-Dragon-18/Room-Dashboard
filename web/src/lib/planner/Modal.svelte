<script lang="ts">
	// Modal — a big centred panel using the browser's built-in <dialog>:
	// Escape closes it, and it traps focus for free.
	import { onMount, type Snippet } from 'svelte';

	let { title, onclose, children }: { title: string; onclose: () => void; children: Snippet } =
		$props();

	let dialog: HTMLDialogElement;
	onMount(() => dialog.showModal());

	// Tapping the dark area around the panel closes it
	function backdropClick(e: MouseEvent) {
		if (e.target === dialog) dialog.close();
	}
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog bind:this={dialog} {onclose} onclick={backdropClick}>
	<div class="panel">
		<header>
			<h2>{title}</h2>
			<button class="x" aria-label="Close" onclick={() => dialog.close()}>✕</button>
		</header>
		{@render children()}
	</div>
</dialog>

<style>
	dialog {
		padding: 0;
		border: none;
		border-radius: 24px;
		background: var(--surface);
		color: var(--text);
		width: min(560px, 92vw);
		max-height: 90vh;
	}
	dialog::backdrop {
		background: rgba(0, 0, 0, 0.6);
	}
	.panel {
		padding: 1.5rem;
	}
	header {
		display: flex;
		align-items: center;
		justify-content: space-between;
		margin-bottom: 1rem;
	}
	h2 {
		margin: 0;
	}
	.x {
		width: 48px;
		height: 48px;
		border: none;
		border-radius: 14px;
		background: var(--surface-2);
		color: var(--text);
		font-size: 1.1rem;
		cursor: pointer;
	}
</style>