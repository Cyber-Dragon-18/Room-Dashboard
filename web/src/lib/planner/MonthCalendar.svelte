<script lang="ts">
	// MonthCalendar — the month grid (left) + the selected day's details (right).
	import { onMount } from 'svelte';
	import { calendar, loadMonth, goMonth, eventOnDay } from '#lib/calendar.svelte.ts';
	import { updateDeadline, type CalendarEvent, type Deadline } from '#lib/api.ts';
	import { handleError } from '#lib/room.svelte.ts';
	import { dayOf, fromDay, monthGrid, timeOf, today } from '#lib/dates.ts';
	import EventForm from './EventForm.svelte';
	import DeadlineForm from './DeadlineForm.svelte';

	onMount(() => {
		loadMonth().catch(handleError);
	});

	const weekdays = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];

	let month = $derived(fromDay(calendar.month));
	let days = $derived(monthGrid(month));
	let title = $derived(month.toLocaleDateString('en-GB', { month: 'long', year: 'numeric' }));
	let isThisMonth = $derived(
		month.getMonth() === new Date().getMonth() && month.getFullYear() === new Date().getFullYear()
	);

	function eventsOn(day: string): CalendarEvent[] {
		return calendar.events
			.filter((e) => eventOnDay(e, day))
			.sort((a, b) => Number(b.all_day) - Number(a.all_day) || a.starts_at.localeCompare(b.starts_at));
	}

	function deadlinesOn(day: string): Deadline[] {
		return calendar.deadlines
			.filter((d) => dayOf(d.due_at) === day)
			.sort((a, b) => a.due_at.localeCompare(b.due_at));
	}

	// The selected day's details
	let selEvents = $derived(eventsOn(calendar.selected));
	let selDeadlines = $derived(deadlinesOn(calendar.selected));
	let selTitle = $derived(
		fromDay(calendar.selected).toLocaleDateString('en-GB', {
			weekday: 'long',
			day: 'numeric',
			month: 'long'
		})
	);

	// Which form is open (null = none). "new" = create; otherwise the item to edit.
	let eventForm = $state<CalendarEvent | 'new' | null>(null);
	let deadlineForm = $state<Deadline | 'new' | null>(null);

	async function toggleDone(d: Deadline) {
		try {
			await updateDeadline(d.id, { done: d.done_at === null });
		} catch (e) {
			handleError(e);
		}
	}
</script>

<div class="calendar">
	<section class="month">
		<header class="nav">
			<button aria-label="Previous month" onclick={() => goMonth(-1)}>‹</button>
			<button class="title" onclick={() => goMonth(0)} disabled={isThisMonth}>{title}</button>
			<button aria-label="Next month" onclick={() => goMonth(1)}>›</button>
		</header>

		<div class="grid">
			{#each weekdays as w (w)}
				<span class="weekday">{w}</span>
			{/each}

			{#each days as day (day)}
				{@const evs = eventsOn(day)}
				{@const dls = deadlinesOn(day)}
				{@const extra = evs.length + dls.length - 3}
				<button
					class="cell"
					class:other={fromDay(day).getMonth() !== month.getMonth()}
					class:today={day === today()}
					class:selected={day === calendar.selected}
					onclick={() => (calendar.selected = day)}
				>
					<span class="num">{fromDay(day).getDate()}</span>
					{#each dls.slice(0, 3) as d (d.id)}
						<span class="chip deadline p-{d.priority}" class:done={d.done_at}>⚑ {d.title}</span>
					{/each}
					{#each evs.slice(0, Math.max(0, 3 - dls.length)) as e (e.id)}
						<span class="chip" style="--c: {e.color || 'var(--muted)'}">{e.title}</span>
					{/each}
					{#if extra > 0}<span class="more">+{extra}</span>{/if}
				</button>
			{/each}
		</div>
	</section>

	<aside class="day">
		<h2>{selTitle}</h2>

		<div class="add">
			<button onclick={() => (eventForm = 'new')}>+ Event</button>
			<button onclick={() => (deadlineForm = 'new')}>+ Deadline</button>
		</div>

		{#if selDeadlines.length === 0 && selEvents.length === 0}
			<p class="empty">Nothing planned.</p>
		{/if}

		<ul>
			{#each selDeadlines as d (d.id)}
				<li class="item p-{d.priority}" class:done={d.done_at}>
					<button
						class="check"
						aria-label={d.done_at ? 'Mark as not done' : 'Mark as done'}
						onclick={() => toggleDone(d)}
					>
						{d.done_at ? '✓' : ''}
					</button>
					<button class="text" onclick={() => (deadlineForm = d)}>
						<b>⚑ {d.title}</b>
						<small>due {timeOf(d.due_at)} · {d.priority}</small>
					</button>
				</li>
			{/each}

			{#each selEvents as e (e.id)}
				<li class="item" style="--c: {e.color || 'var(--muted)'}">
					<span class="bar"></span>
					<button class="text" onclick={() => (eventForm = e)}>
						<b>{e.title}</b>
						<small>
							{#if e.all_day}All day{:else}{timeOf(e.starts_at)} – {timeOf(e.ends_at)}{/if}
						</small>
					</button>
				</li>
			{/each}
		</ul>
	</aside>
</div>

{#if eventForm}
	<EventForm
		event={eventForm === 'new' ? null : eventForm}
		day={calendar.selected}
		onclose={() => (eventForm = null)}
	/>
{/if}

{#if deadlineForm}
	<DeadlineForm
		deadline={deadlineForm === 'new' ? null : deadlineForm}
		day={calendar.selected}
		onclose={() => (deadlineForm = null)}
	/>
{/if}

<style>
	.calendar {
		display: grid;
		grid-template-columns: minmax(0, 2fr) minmax(260px, 1fr);
		gap: 1rem;
		align-items: start;
	}
	@media (max-width: 760px) {
		.calendar {
			grid-template-columns: 1fr; /* phone: day details under the grid */
		}
	}
	button {
		font-family: inherit;
		cursor: pointer;
	}
	.nav {
		display: flex;
		gap: 0.4rem;
		margin-bottom: 0.75rem;
	}
	.nav button {
		min-height: 48px;
		min-width: 48px;
		border: none;
		border-radius: 14px;
		background: var(--surface);
		color: var(--text);
		font-size: 1rem;
		font-weight: 600;
	}
	.nav .title {
		flex: 1;
		font-size: 1.15rem;
	}
	.nav .title:disabled {
		cursor: default;
		color: var(--accent);
	}

	.grid {
		display: grid;
		grid-template-columns: repeat(7, minmax(0, 1fr));
		gap: 4px;
	}
	.weekday {
		text-align: center;
		color: var(--muted);
		font-size: 0.85rem;
		padding-bottom: 0.25rem;
	}
	.cell {
		display: flex;
		flex-direction: column;
		gap: 2px;
		min-height: 84px;
		padding: 0.35rem;
		border: 2px solid transparent;
		border-radius: 12px;
		background: var(--surface);
		color: var(--text);
		text-align: left;
		overflow: hidden;
	}
	.cell.other {
		opacity: 0.4; /* days of the previous/next month */
	}
	.cell.today .num {
		background: var(--accent);
		color: #1a1410;
	}
	.cell.selected {
		border-color: var(--accent);
	}
	.num {
		align-self: flex-start;
		min-width: 1.6rem;
		padding: 0 0.3rem;
		border-radius: 999px;
		font-weight: 700;
		font-size: 0.9rem;
		text-align: center;
	}
	.chip {
		display: block;
		padding: 1px 5px;
		border-radius: 6px;
		border-left: 3px solid var(--c);
		background: color-mix(in srgb, var(--c) 18%, transparent);
		font-size: 0.72rem;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.chip.deadline {
		--c: var(--pc);
		font-weight: 700;
	}
	.chip.done {
		text-decoration: line-through;
		opacity: 0.6;
	}
	.more {
		font-size: 0.72rem;
		color: var(--muted);
	}

	.p-low {
		--pc: var(--ok);
	}
	.p-medium {
		--pc: var(--accent);
	}
	.p-high {
		--pc: var(--danger);
	}

	.day {
		padding: 1rem;
		border-radius: 20px;
		background: var(--surface);
	}
	.day h2 {
		margin: 0 0 0.75rem;
		font-size: 1.15rem;
	}
	.add {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 0.5rem;
		margin-bottom: 0.75rem;
	}
	.add button {
		min-height: 48px;
		border: none;
		border-radius: 14px;
		background: var(--surface-2);
		color: var(--text);
		font-size: 1rem;
		font-weight: 600;
	}
	.empty {
		color: var(--muted);
	}
	ul {
		display: grid;
		gap: 0.5rem;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.item {
		display: flex;
		align-items: stretch;
		gap: 0.6rem;
		padding: 0.5rem;
		border-radius: 14px;
		background: var(--surface-2);
	}
	.bar {
		width: 5px;
		border-radius: 3px;
		background: var(--c);
	}
	.check {
		flex-shrink: 0;
		align-self: center;
		width: 36px;
		height: 36px;
		border-radius: 50%;
		border: 2px solid var(--pc);
		background: none;
		color: #1a1410;
		font-weight: 800;
	}
	.done .check {
		background: var(--pc);
	}
	.text {
		flex: 1;
		display: grid;
		gap: 0.1rem;
		border: none;
		background: none;
		color: var(--text);
		text-align: left;
		font-size: 1rem;
	}
	.text small {
		color: var(--muted);
	}
	.done .text b {
		text-decoration: line-through;
		color: var(--muted);
	}
</style>