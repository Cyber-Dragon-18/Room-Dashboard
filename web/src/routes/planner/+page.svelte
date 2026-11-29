<script lang="ts">
	// Planner — the weekly to-do board: Monday…Sunday + Someday.
	import { onMount } from 'svelte';
	import { planner, loadWeek, goWeek } from '#lib/planner.svelte.ts';
	import { carryOverTodos } from '#lib/api.ts';
	import { handleError } from '#lib/room.svelte.ts';
	import { addDays, fromDay, toDay, today } from '#lib/dates.ts';
	import TodoColumn from '#lib/planner/TodoColumn.svelte';

	onMount(() => {
		loadWeek().catch(handleError);
	});

	// The 7 days of the week on screen
	let days = $derived(
		Array.from({ length: 7 }, (_, i) => {
			const date = addDays(fromDay(planner.weekStart), i);
			const day = toDay(date);
			return {
				day,
				label: date.toLocaleDateString('en-GB', { weekday: 'short' }),
				sublabel: date.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' }),
				isToday: day === today()
			};
		})
	);

	let isThisWeek = $derived(days.some((d) => d.isToday));

	let range = $derived(`${days[0].sublabel} – ${days[6].sublabel}`);

	let carrying = $state(false);
	async function carryOver() {
		carrying = true;
		try {
			await carryOverTodos();
		} catch (e) {
			handleError(e);
		} finally {
			carrying = false;
		}
	}
</script>

<header class="top">
	<h1>Planner</h1>
	<div class="nav">
		<button aria-label="Previous week" onclick={() => goWeek(-1)}>‹</button>
		<button class="range" onclick={() => goWeek(0)} disabled={isThisWeek}>
			{isThisWeek ? 'This week' : range}
		</button>
		<button aria-label="Next week" onclick={() => goWeek(1)}>›</button>
	</div>
	<button class="ghost" onclick={carryOver} disabled={carrying}>
		{carrying ? 'Moving…' : '↻ Unfinished → today'}
	</button>
</header>

<div class="board">
	{#each days as d (d.day)}
		<TodoColumn
			label={d.label}
			sublabel={d.sublabel}
			day={d.day}
			isToday={d.isToday}
			todos={planner.todos.filter((t) => t.day === d.day)}
		/>
	{/each}
	<TodoColumn label="Someday" day={null} todos={planner.todos.filter((t) => t.day === null)} />
</div>

<style>
	.top {
		display: flex;
		align-items: center;
		gap: 1rem;
		flex-wrap: wrap;
		margin-bottom: 1rem;
	}
	h1 {
		margin: 0;
	}
	.nav {
		display: flex;
		gap: 0.4rem;
	}
	button {
		min-height: 48px;
		min-width: 48px;
		padding: 0 1rem;
		border: none;
		border-radius: 14px;
		background: var(--surface);
		color: var(--text);
		font-size: 1rem;
		font-weight: 600;
		cursor: pointer;
	}
	.range:disabled {
		opacity: 1;
		cursor: default;
		color: var(--accent);
	}
	.ghost {
		margin-left: auto;
		color: var(--muted);
	}
	button:disabled {
		opacity: 0.5;
	}
	/* 8 columns side by side; on a narrow screen, swipe sideways */
	.board {
		display: grid;
		grid-template-columns: repeat(8, minmax(180px, 1fr));
		gap: 0.75rem;
		align-items: start;
		overflow-x: auto;
		padding-bottom: 1rem;
		scroll-snap-type: x proximity;
	}
	.board > :global(*) {
		scroll-snap-align: start;
	}
</style>