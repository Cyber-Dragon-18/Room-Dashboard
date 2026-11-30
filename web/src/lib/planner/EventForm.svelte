<script lang="ts">
	// EventForm — create or edit a calendar event.
	// `event` given → edit it; null → create a new one on `day`.
	import { untrack } from 'svelte';
	import { createEvent, updateEvent, deleteEvent, type CalendarEvent } from '#lib/api.ts';
	import { handleError } from '#lib/room.svelte.ts';
	import { dayOf, timeOf, toISO } from '#lib/dates.ts';
	import Modal from './Modal.svelte';
	import './form.css';

	type Props = { event: CalendarEvent | null; day: string; onclose: () => void };
	let { event, day, onclose }: Props = $props();

	// Start the form from the event (or sensible defaults). untrack: read the
	// props ONCE — typing in the form must not be overwritten by them.
	const init = untrack(() => ({
		title: event?.title ?? '',
		notes: event?.notes ?? '',
		date: event ? dayOf(event.starts_at) : day,
		start: event ? timeOf(event.starts_at) : '10:00',
		end: event ? timeOf(event.ends_at) : '11:00',
		allDay: event?.all_day ?? false,
		color: event?.color ?? ''
	}));

	let title = $state(init.title);
	let notes = $state(init.notes);
	let date = $state(init.date);
	let start = $state(init.start);
	let end = $state(init.end);
	let allDay = $state(init.allDay);
	let color = $state(init.color);
	let error = $state('');
	let busy = $state(false);

	const colors = ['', '#f2a65a', '#e5736b', '#8fcf8a', '#6fb3e0', '#b48ce0'];

	async function save() {
		if (!title.trim()) {
			error = 'Give it a title';
			return;
		}
		// All-day: the whole local day. Otherwise the chosen times.
		const starts_at = toISO(date, allDay ? '00:00' : start);
		const ends_at = toISO(date, allDay ? '23:59' : end);
		if (ends_at < starts_at) {
			error = 'The end is before the start';
			return;
		}

		busy = true;
		error = '';
		const input = { title: title.trim(), notes, starts_at, ends_at, all_day: allDay, color };
		try {
			if (event) await updateEvent(event.id, input);
			else await createEvent(input);
			onclose(); // the WebSocket event updates the calendar
		} catch (e) {
			handleError(e);
			error = e instanceof Error ? e.message : String(e);
		} finally {
			busy = false;
		}
	}

	async function remove() {
		if (!event || !confirm(`Delete "${event.title}"?`)) return;
		busy = true;
		try {
			await deleteEvent(event.id);
			onclose();
		} catch (e) {
			handleError(e);
		} finally {
			busy = false;
		}
	}
</script>

<Modal title={event ? 'Edit event' : 'New event'} {onclose}>
	<form class="form" onsubmit={(e) => { e.preventDefault(); save(); }}>
		<label>
			Title
			<input bind:value={title} placeholder="Calculus class" />
		</label>

		<label>
			Day
			<input type="date" bind:value={date} required />
		</label>

		<label class="toggle">
			<input type="checkbox" bind:checked={allDay} />
			All day
		</label>

		{#if !allDay}
			<div class="row">
				<label>
					Starts
					<input type="time" bind:value={start} required />
				</label>
				<label>
					Ends
					<input type="time" bind:value={end} required />
				</label>
			</div>
		{/if}

		<div class="colors" role="radiogroup" aria-label="Colour">
			{#each colors as c (c)}
				<button
					type="button"
					class="swatch"
					class:selected={color === c}
					style="--c: {c || 'var(--surface-2)'}"
					aria-label={c || 'Default colour'}
					aria-checked={color === c}
					role="radio"
					onclick={() => (color = c)}
				></button>
			{/each}
		</div>

		<label>
			Notes
			<textarea bind:value={notes}></textarea>
		</label>

		{#if error}<p class="error">{error}</p>{/if}

		<div class="buttons">
			{#if event}
				<button type="button" class="danger" onclick={remove} disabled={busy}>Delete</button>
			{/if}
			<button type="submit" class="primary" disabled={busy}>{busy ? 'Saving…' : 'Save'}</button>
		</div>
	</form>
</Modal>

<style>
	.colors {
		display: flex;
		gap: 0.6rem;
	}
	.swatch {
		width: 44px;
		height: 44px;
		border-radius: 50%;
		border: 3px solid transparent;
		background: var(--c);
		cursor: pointer;
	}
	.swatch.selected {
		border-color: var(--text);
	}
</style>