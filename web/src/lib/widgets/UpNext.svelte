<script lang="ts">
	// UpNext — "what's next today": today's events as a short timeline.
	// The current one is marked NOW; finished ones fade out.
	import { onMount } from 'svelte';
	import { handleError } from '#lib/room.svelte.ts';
	import { todayState, loadToday, watchMidnight, relative, useNow } from '#lib/today.svelte.ts';
	import { dayOf, timeOf } from '#lib/dates.ts';

	onMount(() => {
		loadToday().catch(handleError);
		return watchMidnight();
	});

	const now = useNow();

	let allDay = $derived(todayState.events.filter((e) => e.all_day));
	let timed = $derived(
		todayState.events.filter((e) => !e.all_day).sort((a, b) => a.starts_at.localeCompare(b.starts_at))
	);

	// Deadlines due later today also belong in "what's next"
	let dueToday = $derived(
		todayState.deadlines.filter(
			(d) => d.done_at === null && dayOf(d.due_at) <= todayState.day && new Date(d.due_at) > now.value
		)
	);

	function status(startsAt: string, endsAt: string): 'past' | 'now' | 'later' {
		const n = now.value.getTime();
		if (new Date(endsAt).getTime() <= n) return 'past';
		if (new Date(startsAt).getTime() <= n) return 'now';
		return 'later';
	}

	// Timed events that started before today (multi-day) show "…" instead of a start time
	function startLabel(iso: string): string {
		return dayOf(iso) < todayState.day ? '…' : timeOf(iso);
	}
	let nothing = $derived(todayState.loaded && todayState.events.length === 0 && dueToday.length === 0);
</script>

<div class="widget">
	<h3>Up next today</h3>

	{#if nothing}
		<p class="empty">Free day — nothing scheduled.</p>
	{/if}

	<ul>
		{#each allDay as e (e.id)}
			<li style="--c: {e.color || 'var(--muted)'}">
				<span class="time">All day</span>
				<span class="title">{e.title}</span>
			</li>
		{/each}

		{#each timed as e (e.id)}
			{@const s = status(e.starts_at, e.ends_at)}
			<li class={s} style="--c: {e.color || 'var(--muted)'}">
				<span class="time">{startLabel(e.starts_at)}</span>
				<span class="title">{e.title}</span>
				{#if s === 'now'}
					<span class="badge">NOW</span>
				{:else if s === 'later'}
					<span class="rel">{relative(e.starts_at, now.value)}</span>
				{/if}
			</li>
		{/each}

		{#each dueToday as d (d.id)}
			<li class="deadline">
				<span class="time">{timeOf(d.due_at)}</span>
				<span class="title">⚑ {d.title}</span>
				<span class="rel">due {relative(d.due_at, now.value)}</span>
			</li>
		{/each}
	</ul>
</div>

<style>
	.widget {
		height: 100%;
		display: flex;
		flex-direction: column;
		min-height: 0;
	}
	h3 {
		margin: 0 0 0.5rem;
		color: var(--muted);
		font-size: 1rem;
		font-weight: 600;
	}
	.empty {
		color: var(--muted);
		margin: 0.25rem 0;
	}
	ul {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
		display: grid;
		align-content: start;
		gap: 0.4rem;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		min-height: 44px;
		padding: 0 0.75rem;
		border-left: 4px solid var(--c);
		border-radius: 10px;
		background: var(--surface-2);
	}
	li.past {
		opacity: 0.4;
	}
	li.now {
		background: color-mix(in srgb, var(--c) 22%, var(--surface-2));
	}
	li.deadline {
		--c: var(--danger);
	}
	.time {
		width: 3.4rem;
		flex-shrink: 0;
		color: var(--muted);
		font-variant-numeric: tabular-nums;
		font-size: 0.9rem;
	}
	.title {
		flex: 1;
		min-width: 0;
		font-weight: 600;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.rel {
		color: var(--muted);
		font-size: 0.85rem;
		white-space: nowrap;
	}
	.badge {
		padding: 2px 8px;
		border-radius: 999px;
		background: var(--accent);
		color: #1a1410;
		font-size: 0.75rem;
		font-weight: 800;
	}
</style>