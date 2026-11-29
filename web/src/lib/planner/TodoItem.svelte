<script lang="ts">
	// TodoItem — one to-do. Tap the circle to tick it; tap the text to open
	// its actions (rename, move to another day, delete).
	import { updateTodo, deleteTodo, type Todo, type TodoChanges } from '#lib/api.ts';
	import { handleError } from '#lib/room.svelte.ts';
	import { addDays, fromDay, toDay, today } from '#lib/dates.ts';

	let { todo }: { todo: Todo } = $props();

	let open = $state(false); // actions visible?
	let editing = $state(false);
	let draft = $state('');
	let busy = $state(false);

	let done = $derived(todo.done_at !== null);

	// The server sends a WebSocket event after each change, which updates the
	// board for every screen (this one included) — so we don't edit `todo` here.
	async function change(changes: TodoChanges) {
		busy = true;
		try {
			await updateTodo(todo.id, changes);
		} catch (e) {
			handleError(e);
		} finally {
			busy = false;
		}
	}

	async function remove() {
		busy = true;
		try {
			await deleteTodo(todo.id);
		} catch (e) {
			handleError(e);
			busy = false;
		}
	}

	function startEdit() {
		draft = todo.title;
		editing = true;
	}

	async function saveEdit() {
		const title = draft.trim();
		editing = false;
		if (title && title !== todo.title) await change({ title });
	}

	// Move one day earlier/later
	function shift(days: number) {
		if (todo.day) change({ day: toDay(addDays(fromDay(todo.day), days)) });
	}
</script>

<li class="todo" class:done class:open>
	<div class="row">
		<button
			class="check"
			aria-label={done ? 'Mark as not done' : 'Mark as done'}
			aria-pressed={done}
			disabled={busy}
			onclick={() => change({ done: !done })}
		>
			{done ? '✓' : ''}
		</button>

		{#if editing}
			<form class="edit" onsubmit={(e) => { e.preventDefault(); saveEdit(); }}>
				<!-- svelte-ignore a11y_autofocus -->
				<input bind:value={draft} autofocus onblur={saveEdit} />
			</form>
		{:else}
			<button class="title" onclick={() => (open = !open)}>{todo.title}</button>
		{/if}
	</div>

	{#if open && !editing}
		<div class="actions">
			{#if todo.day}
				<button aria-label="Move to previous day" disabled={busy} onclick={() => shift(-1)}>‹</button>
				<button aria-label="Move to next day" disabled={busy} onclick={() => shift(1)}>›</button>
				<button disabled={busy} onclick={() => change({ someday: true })}>Someday</button>
			{:else}
				<button disabled={busy} onclick={() => change({ day: today() })}>Today</button>
			{/if}
			<button disabled={busy} onclick={startEdit}>Rename</button>
			<button class="danger" aria-label="Delete" disabled={busy} onclick={remove}>✕</button>
		</div>
	{/if}
</li>

<style>
	.todo {
		list-style: none;
		background: var(--surface-2);
		border-radius: 14px;
		padding: 0.5rem;
	}
	.row {
		display: flex;
		align-items: center;
		gap: 0.6rem;
	}
	.check {
		flex-shrink: 0;
		width: 36px;
		height: 36px; /* finger-sized */
		border-radius: 50%;
		border: 2px solid var(--muted);
		background: none;
		color: #1a1410;
		font-weight: 800;
		cursor: pointer;
	}
	.done .check {
		background: var(--accent);
		border-color: var(--accent);
	}
	.title {
		flex: 1;
		min-height: 36px;
		border: none;
		background: none;
		color: var(--text);
		font-size: 1rem;
		text-align: left;
		cursor: pointer;
		overflow-wrap: anywhere;
	}
	.done .title {
		color: var(--muted);
		text-decoration: line-through;
	}
	.edit {
		flex: 1;
	}
	.edit input {
		width: 100%;
		box-sizing: border-box;
		padding: 0.4rem 0.5rem;
		border-radius: 8px;
		border: 1px solid var(--accent);
		background: var(--surface);
		color: var(--text);
		font-size: 1rem;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: 0.35rem;
		margin-top: 0.5rem;
	}
	.actions button {
		min-height: 40px;
		min-width: 40px;
		padding: 0 0.7rem;
		border: none;
		border-radius: 10px;
		background: var(--surface);
		color: var(--text);
		font-weight: 600;
		cursor: pointer;
	}
	.actions .danger {
		margin-left: auto;
		color: var(--danger);
	}
	button:disabled {
		opacity: 0.5;
	}
</style>