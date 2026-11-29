// planner.svelte.ts — shared, live state of the weekly to-do board.
// Same idea as room.svelte.ts: one shared object, updated by API calls
// AND by WebSocket events (so phone and tablet stay in sync).

import { getTodos, type Todo } from './api.ts';
import { addDays, startOfWeek, toDay } from './dates.ts';

export const planner = $state({
	weekStart: toDay(startOfWeek(new Date())), // Monday, "YYYY-MM-DD"
	todos: [] as Todo[],
	loading: false
});

// Load the to-dos of the current week (+ all Someday ones)
export async function loadWeek(): Promise<void> {
	planner.loading = true;
	try {
		const start = new Date(planner.weekStart + 'T00:00');
		planner.todos = await getTodos(planner.weekStart, toDay(addDays(start, 6)));
	} finally {
		planner.loading = false;
	}
}

// Move the board by whole weeks: -1 = previous, +1 = next, 0 = back to this week
export function goWeek(delta: number): void {
	const base = delta === 0 ? new Date() : addDays(new Date(planner.weekStart + 'T00:00'), delta * 7);
	planner.weekStart = toDay(startOfWeek(base));
	loadWeek();
}

// Is this day inside the week currently on screen?
function inWeek(day: string | null): boolean {
	if (day === null) return true; // Someday is always shown
	const end = toDay(addDays(new Date(planner.weekStart + 'T00:00'), 6));
	return day >= planner.weekStart && day <= end; // "YYYY-MM-DD" strings sort like dates
}

// Called from room.svelte.ts for todo.created / todo.updated / todo.deleted
export function applyTodoEvent(type: string, todo: Todo): void {
	const i = planner.todos.findIndex((t) => t.id === todo.id);

	if (type === 'todo.deleted' || !inWeek(todo.day)) {
		// gone, or moved to a week we're not looking at
		if (i !== -1) planner.todos.splice(i, 1);
		return;
	}
	if (i === -1) planner.todos.push(todo);
	else planner.todos[i] = todo;
}