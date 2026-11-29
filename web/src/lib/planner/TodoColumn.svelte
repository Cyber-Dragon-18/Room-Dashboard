<script lang="ts">
	// TodoColumn — one day (or "Someday"): its to-dos + a field to add one.
	import { createTodo, type Todo } from '#lib/api.ts';
	import { handleError } from '#lib/room.svelte.ts';
	import TodoItem from './TodoItem.svelte';

	type Props = {
		label: string; // "Mon"
		sublabel?: string; // "30 Nov"
		day: string | null; // null = Someday
		isToday?: boolean;
		todos: Todo[];
	};
	let { label, sublabel = '', day, isToday = false, todos }: Props = $props();

	// Not done first (in their order), then done ones at the bottom
	let sorted = $derived(
		[...todos].sort(
			(a, b) =>
				Number(a.done_at !== null) - Number(b.done_at !== null) ||
				a.position - b.position ||
				a.id - b.id
		)
	);
	let left = $derived(todos.filter((t) => t.done_at === null).length);

	let input = $state('');

	async function add() {
		const title = input.trim();
		if (!title) return;
		input = '';
		try {
			await createTodo(title, day); // the WebSocket event adds it to the board
		} catch (e) {
			handleError(e);
			input = title; // give the text back so it isn't lost
		}
	}
</script>

<section class="column" class:today={isToday}>
	<header>
		<span class="label">{label}</span>
		{#if sublabel}<span class="sub">{sublabel}</span>{/if}
		{#if left > 0}<span class="count">{left}</span>{/if}
	</header>

	<ul>
		{#each sorted as todo (todo.id)}
			<TodoItem {todo} />
		{/each}
	</ul>

	<form onsubmit={(e) => { e.preventDefault(); add(); }}>
		<input bind:value={input} placeholder="+ Add" aria-label="Add a to-do to {label}" />
	</form>
</section>

<style>
	.column {
		display: flex;
		flex-direction: column;
		gap: 0.6rem;
		min-width: 0;
		padding: 0.75rem;
		border-radius: 18px;
		background: var(--surface);
		border: 2px solid transparent;
	}
	.column.today {
		border-color: color-mix(in srgb, var(--accent) 60%, transparent);
	}
	header {
		display: flex;
		align-items: baseline;
		gap: 0.4rem;
	}
	.label {
		font-weight: 700;
		font-size: 1.05rem;
	}
	.today .label {
		color: var(--accent);
	}
	.sub {
		color: var(--muted);
		font-size: 0.9rem;
	}
	.count {
		margin-left: auto;
		min-width: 1.5rem;
		padding: 0.05rem 0.45rem;
		border-radius: 999px;
		background: var(--surface-2);
		color: var(--muted);
		font-size: 0.85rem;
		text-align: center;
	}
	ul {
		display: grid;
		gap: 0.45rem;
		margin: 0;
		padding: 0;
	}
	input {
		width: 100%;
		box-sizing: border-box;
		min-height: 44px;
		padding: 0 0.7rem;
		border-radius: 12px;
		border: 1px dashed var(--surface-2);
		background: none;
		color: var(--text);
		font-size: 1rem;
	}
	input:focus {
		outline: none;
		border-style: solid;
		border-color: var(--accent);
	}
</style>