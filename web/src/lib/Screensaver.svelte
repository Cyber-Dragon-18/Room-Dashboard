<script lang="ts">
	// Screensaver — after a few idle minutes: a big calm clock + what's next.
	// It drifts a little every minute so nothing sits in the same place for hours.
	// At night it's very dim. Any tap closes it (and that tap doesn't click what's below).
	import { tablet, wake } from '#lib/tablet.svelte.ts';
	import { todayState, loadToday, useNow } from '#lib/today.svelte.ts';
	import { timeOf } from '#lib/dates.ts';
	import { onMount } from 'svelte';

	onMount(() => {
		loadToday().catch(() => {});
	});

	const now = useNow();

	let time = $derived(now.value.toLocaleTimeString('pt-PT', { hour: '2-digit', minute: '2-digit' }));
	let date = $derived(now.value.toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long' }));

	// The next timed event still to come today
	let next = $derived(
		todayState.events
			.filter((e) => !e.all_day && new Date(e.starts_at) > now.value)
			.sort((a, b) => a.starts_at.localeCompare(b.starts_at))[0]
	);
	let left = $derived(todayState.todos.filter((t) => t.done_at === null).length);

	// Drift: a different small offset each minute
	let offset = $derived.by(() => {
		const m = now.value.getHours() * 60 + now.value.getMinutes();
		return { x: Math.sin(m * 1.7) * 12, y: Math.cos(m * 1.3) * 10 }; // in vw / vh
	});

	function close(e: PointerEvent) {
		e.preventDefault();
		e.stopPropagation();
		wake();
	}
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="saver" class:night={tablet.night} onpointerdown={close}>
	<div class="content" style="transform: translate({offset.x}vw, {offset.y}vh)">
		<span class="time">{time}</span>
		<span class="date">{date}</span>
		{#if next}<span class="next">{timeOf(next.starts_at)} · {next.title}</span>{/if}
		{#if left > 0}<span class="todos">{left} to-do{left === 1 ? '' : 's'} left today</span>{/if}
	</div>
</div>

<style>
	.saver {
		position: fixed;
		inset: 0;
		z-index: 1000;
		display: grid;
		place-items: center;
		background: #000;
		color: var(--text);
		cursor: none;
	}
	.content {
		display: grid;
		justify-items: center;
		gap: 0.5rem;
		transition: transform 4s ease;
	}
	.time {
		font-size: clamp(5rem, 18vw, 12rem);
		font-weight: 700;
		line-height: 1;
		letter-spacing: -0.03em;
	}
	.date {
		color: var(--muted);
		font-size: 1.5rem;
	}
	.next {
		margin-top: 1rem;
		color: var(--accent);
		font-size: 1.3rem;
	}
	.todos {
		color: var(--muted);
	}
	.night .content {
		opacity: 0.3; /* bedroom-friendly */
	}
</style>