<script lang="ts">
	// DeadlineForm — create or edit a deadline.
	import { untrack } from 'svelte';
	import { createDeadline, updateDeadline, deleteDeadline, type Deadline } from '#lib/api.ts';
	import { handleError } from '#lib/room.svelte.ts';
	import { dayOf, timeOf, toISO } from '#lib/dates.ts';
	import Modal from './Modal.svelte';
	import './form.css';

	type Props = { deadline: Deadline | null; day: string; onclose: () => void };
	let { deadline, day, onclose }: Props = $props();

	const init = untrack(() => ({
		title: deadline?.title ?? '',
		notes: deadline?.notes ?? '',
		date: deadline ? dayOf(deadline.due_at) : day,
		time: deadline ? timeOf(deadline.due_at) : '23:59',
		priority: deadline?.priority ?? ('medium' as Deadline['priority'])
	}));

	let title = $state(init.title);
	let notes = $state(init.notes);
	let date = $state(init.date);
	let time = $state(init.time);
	let priority = $state(init.priority);
	let error = $state('');
	let busy = $state(false);

	const priorities: Deadline['priority'][] = ['low', 'medium', 'high'];

	async function save() {
		if (!title.trim()) {
			error = 'Give it a title';
			return;
		}
		busy = true;
		error = '';
		const input = { title: title.trim(), notes, due_at: toISO(date, time), priority };
		try {
			if (deadline) await updateDeadline(deadline.id, input);
			else await createDeadline(input);
			onclose();
		} catch (e) {
			handleError(e);
			error = e instanceof Error ? e.message : String(e);
		} finally {
			busy = false;
		}
	}

	async function remove() {
		if (!deadline || !confirm(`Delete "${deadline.title}"?`)) return;
		busy = true;
		try {
			await deleteDeadline(deadline.id);
			onclose();
		} catch (e) {
			handleError(e);
		} finally {
			busy = false;
		}
	}
</script>

<Modal title={deadline ? 'Edit deadline' : 'New deadline'} {onclose}>
	<form class="form" onsubmit={(e) => { e.preventDefault(); save(); }}>
		<label>
			Title
			<input bind:value={title} placeholder="IDS checkpoint 2" />
		</label>

		<div class="row">
			<label>
				Due day
				<input type="date" bind:value={date} required />
			</label>
			<label>
				Time
				<input type="time" bind:value={time} required />
			</label>
		</div>

		<div class="priority" role="radiogroup" aria-label="Priority">
			{#each priorities as p (p)}
				<button
					type="button"
					role="radio"
					aria-checked={priority === p}
					class="p-{p}"
					class:selected={priority === p}
					onclick={() => (priority = p)}
				>
					{p}
				</button>
			{/each}
		</div>

		<label>
			Notes
			<textarea bind:value={notes}></textarea>
		</label>

		{#if error}<p class="error">{error}</p>{/if}

		<div class="buttons">
			{#if deadline}
				<button type="button" class="danger" onclick={remove} disabled={busy}>Delete</button>
			{/if}
			<button type="submit" class="primary" disabled={busy}>{busy ? 'Saving…' : 'Save'}</button>
		</div>
	</form>
</Modal>

<style>
	.priority {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 0.5rem;
	}
	.priority button {
		min-height: 48px;
		border: 2px solid transparent;
		border-radius: 12px;
		background: var(--surface-2);
		color: var(--muted);
		font-size: 1rem;
		font-weight: 600;
		text-transform: capitalize;
		cursor: pointer;
	}
	.priority .selected {
		color: var(--text);
		border-color: var(--pc);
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
</style>