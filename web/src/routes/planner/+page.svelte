<script lang="ts">
	// Planner — two views: the weekly to-do board and the month calendar.
	import WeekBoard from '#lib/planner/WeekBoard.svelte';
	import MonthCalendar from '#lib/planner/MonthCalendar.svelte';

	type View = 'week' | 'month';

	// Remember the last view on this device (try/catch: storage can be unavailable)
	function savedView(): View {
		try {
			return localStorage.getItem('planner-view') === 'month' ? 'month' : 'week';
		} catch {
			return 'week';
		}
	}

	let view = $state<View>(savedView());

	function show(v: View) {
		view = v;
		try {
			localStorage.setItem('planner-view', v);
		} catch {
			/* not important */
		}
	}
</script>

<header class="top">
	<h1>Planner</h1>
	<div class="tabs" role="tablist">
		<button role="tab" aria-selected={view === 'week'} class:active={view === 'week'} onclick={() => show('week')}>
			Week
		</button>
		<button role="tab" aria-selected={view === 'month'} class:active={view === 'month'} onclick={() => show('month')}>
			Month
		</button>
	</div>
</header>

{#if view === 'week'}
	<WeekBoard />
{:else}
	<MonthCalendar />
{/if}

<style>
	.top {
		display: flex;
		align-items: center;
		gap: 1.25rem;
		margin-bottom: 1rem;
	}
	h1 {
		margin: 0;
	}
	.tabs {
		display: grid;
		grid-template-columns: 1fr 1fr;
		padding: 4px;
		border-radius: 16px;
		background: var(--surface);
	}
	.tabs button {
		min-height: 44px;
		min-width: 96px;
		border: none;
		border-radius: 12px;
		background: none;
		color: var(--muted);
		font-size: 1rem;
		font-weight: 600;
		cursor: pointer;
	}
	.tabs .active {
		background: var(--surface-2);
		color: var(--text);
	}
</style>