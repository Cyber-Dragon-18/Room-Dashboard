<script lang="ts">
	// NextDeadline — the closest unfinished deadline, big, with a countdown.
	// Turns amber under 3 days and red under 24 h (or when late).
	import { onMount } from 'svelte';
	import { updateDeadline } from '#lib/api.ts';
	import { handleError } from '#lib/room.svelte.ts';
	import { todayState, loadToday, watchMidnight, relative, useNow } from '#lib/today.svelte.ts';

	onMount(() => {
		loadToday().catch(handleError);
		return watchMidnight();
	});

	const now = useNow();

	let open = $derived(
		todayState.deadlines.filter((d) => d.done_at === null).sort((a, b) => a.due_at.localeCompare(b.due_at))
	);
	let next = $derived(open[0]);
	let after = $derived(open.slice(1, 3));

	let hoursLeft = $derived(next ? (new Date(next.due_at).getTime() - now.value.getTime()) / 3_600_000 : 0);
	let urgency = $derived(hoursLeft < 24 ? 'red' : hoursLeft < 72 ? 'amber' : 'calm');

	function when(iso: string) {
		return new Date(iso).toLocaleString('en-GB', {
			weekday: 'short',
			day: 'numeric',
			month: 'short',
			hour: '2-digit',
			minute: '2-digit'
		});
	}

	async function done() {
		if (!next) return;
		try {
			await updateDeadline(next.id, { done: true });
		} catch (e) {
			handleError(e);
		}
	}
</script>

<div class="widget {urgency}">
	<h3>Next deadline</h3>

	{#if next}
		<div class="main">
			<span class="countdown">{relative(next.due_at, now.value)}</span>
			<span class="title">{next.title}</span>
			<span class="when">{when(next.due_at)} · {next.priority}</span>
		</div>
		<div class="foot">
			{#if after.length}
				<span class="after">
					Then: {after.map((d) => `${d.title} (${relative(d.due_at, now.value)})`).join(', ')}
				</span>
			{/if}
			<button onclick={done}>✓ Done</button>
		</div>
	{:else if todayState.loaded}
		<p class="empty">No deadlines. Enjoy it.</p>
	{/if}
</div>

<style>
	.widget {
		--c: var(--ok);
		height: 100%;
		display: flex;
		flex-direction: column;
		border-left: 6px solid var(--c);
		padding-left: 0.75rem;
		margin-left: -0.25rem;
	}
	.amber {
		--c: var(--accent);
	}
	.red {
		--c: var(--danger);
	}
	h3 {
		margin: 0 0 0.5rem;
		color: var(--muted);
		font-size: 1rem;
		font-weight: 600;
	}
	.main {
		flex: 1;
		display: flex;
		flex-direction: column;
		justify-content: center;
		min-width: 0;
	}
	.countdown {
		color: var(--c);
		font-size: clamp(1.6rem, 4vw, 2.6rem);
		font-weight: 800;
		line-height: 1.1;
	}
	.title {
		font-size: 1.2rem;
		font-weight: 600;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.when,
	.after,
	.empty {
		color: var(--muted);
	}
	.foot {
		display: flex;
		align-items: center;
		gap: 0.75rem;
	}
	.after {
		flex: 1;
		font-size: 0.85rem;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	button {
		margin-left: auto;
		min-height: 44px;
		padding: 0 1rem;
		border: none;
		border-radius: 12px;
		background: var(--surface-2);
		color: var(--text);
		font: inherit;
		font-weight: 600;
		cursor: pointer;
	}
</style>