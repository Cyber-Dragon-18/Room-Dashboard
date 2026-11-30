<script lang="ts">
	// TodayTodos — today's to-dos: tick them off, or add one quickly.
	import { onMount } from 'svelte';
	import { createTodo, updateTodo, type Todo } from '#lib/api.ts';
	import { handleError } from '#lib/room.svelte.ts';
	import { todayState, loadToday, watchMidnight } from '#lib/today.svelte.ts';

	onMount(() => {
		loadToday().catch(handleError);
		return watchMidnight();
	});

	// Not done first, then by position
	let todos = $derived(
		[...todayState.todos].sort(
			(a, b) => Number(a.done_at !== null) - Number(b.done_at !== null) || a.position - b.position
		)
	);
	let doneCount = $derived(todos.filter((t) => t.done_at).length);

	async function toggle(t: Todo) {
		try {
			await updateTodo(t.id, { done: t.done_at === null });
		} catch (e) {
			handleError(e);
		}
	}

	let draft = $state('');
	async function add(e: SubmitEvent) {
		e.preventDefault();
		const title = draft.trim();
		if (!title) return;
		draft = '';
		try {
			await createTodo(title, todayState.day); // the WebSocket event adds it to the list
		} catch (err) {
			handleError(err);
		}
	}
</script>

<div class="widget">
	<header>
		<h3>Today</h3>
		{#if todos.length}<span class="count">{doneCount}/{todos.length}</span>{/if}
	</header>

	{#if todayState.loaded && todos.length === 0}
		<p class="empty">Nothing for today 🎉</p>
	{/if}

	<ul>
		{#each todos as t (t.id)}
			<li class:done={t.done_at}>
				<button aria-label={t.done_at ? 'Mark as not done' : 'Mark as done'} onclick={() => toggle(t)}>
					<span class="check">{t.done_at ? '✓' : ''}</span>
					<span class="title">{t.title}</span>
				</button>
			</li>
		{/each}
	</ul>

	<form onsubmit={add}>
		<input bind:value={draft} placeholder="+ Add for today" enterkeyhint="done" />
	</form>
</div>

<style>
	.widget {
		height: 100%;
		display: flex;
		flex-direction: column;
		min-height: 0;
	}
	header {
		display: flex;
		justify-content: space-between;
		margin-bottom: 0.5rem;
	}
	h3 {
		margin: 0;
		color: var(--muted);
		font-size: 1rem;
		font-weight: 600;
	}
	.count {
		color: var(--muted);
		font-variant-numeric: tabular-nums;
	}
	.empty {
		color: var(--muted);
		margin: 0.25rem 0;
	}
	ul {
		flex: 1;
		min-height: 0;
		overflow-y: auto; /* scroll inside the widget if there are many */
		margin: 0;
		padding: 0;
		list-style: none;
	}
	li button {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		width: 100%;
		min-height: 48px;
		border: none;
		background: none;
		color: var(--text);
		font: inherit;
		font-size: 1.05rem;
		text-align: left;
		cursor: pointer;
	}
	.check {
		flex-shrink: 0;
		display: grid;
		place-items: center;
		width: 30px;
		height: 30px;
		border-radius: 50%;
		border: 2px solid var(--accent);
		color: #1a1410;
		font-weight: 800;
	}
	.done .check {
		background: var(--accent);
	}
	.done .title {
		text-decoration: line-through;
		color: var(--muted);
	}
	input {
		width: 100%;
		min-height: 44px;
		margin-top: 0.5rem;
		padding: 0 0.75rem;
		border: none;
		border-radius: 12px;
		background: var(--surface-2);
		color: var(--text);
		font: inherit;
	}
</style>