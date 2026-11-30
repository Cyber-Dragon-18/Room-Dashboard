// today.svelte.ts — shared, live state for the Home widgets: what matters TODAY.
// Kept separate from planner/calendar, because those follow whatever week/month
// is on screen, while the Home widgets always show today.

import { getTodos, getEvents, getDeadlines, type Todo, type CalendarEvent, type Deadline } from './api.ts';
import { addDays, fromDay, today } from './dates.ts';

export const todayState = $state({
	day: today(), // "YYYY-MM-DD"
	todos: [] as Todo[], // today's to-dos (not Someday)
	events: [] as CalendarEvent[], // events touching today
	deadlines: [] as Deadline[], // all deadlines the server returns (not done + recently done)
	loaded: false
});

// Several widgets share this state; only load once at the same time.
let loading: Promise<void> | null = null;

export function loadToday(): Promise<void> {
	loading ??= (async () => {
		try {
			const day = today();
			const [todos, events, deadlines] = await Promise.all([
				getTodos(day, day),
				getEvents(day, day),
				getDeadlines()
			]);
			todayState.day = day;
			todayState.todos = todos.filter((t) => t.day === day); // the API also sends Someday ones
			todayState.events = events;
			todayState.deadlines = deadlines;
			todayState.loaded = true;
		} finally {
			loading = null;
		}
	})();
	return loading;
}

// The tablet stays on for days: when midnight passes, reload for the new day.
// Call this from a widget's onMount; it returns the cleanup function.
let watchers = 0;
let timer: ReturnType<typeof setInterval> | undefined;

export function watchMidnight(): () => void {
	if (watchers++ === 0) {
		timer = setInterval(() => {
			if (today() !== todayState.day) loadToday();
		}, 60_000);
	}
	return () => {
		if (--watchers === 0) clearInterval(timer);
	};
}

// ---- WebSocket updates (called from room.svelte.ts) ----

function upsert<T extends { id: number }>(list: T[], item: T, keep: boolean): void {
	const i = list.findIndex((x) => x.id === item.id);
	if (!keep) {
		if (i !== -1) list.splice(i, 1);
	} else if (i === -1) {
		list.push(item);
	} else {
		list[i] = item;
	}
}

export function applyTodayTodo(type: string, t: Todo): void {
	upsert(todayState.todos, t, type !== 'todo.deleted' && t.day === todayState.day);
}

export function applyTodayEvent(type: string, e: CalendarEvent): void {
	const start = fromDay(todayState.day);
	const touchesToday = new Date(e.starts_at) < addDays(start, 1) && new Date(e.ends_at) >= start;
	upsert(todayState.events, e, type !== 'event.deleted' && touchesToday);
}

export function applyTodayDeadline(type: string, d: Deadline): void {
	upsert(todayState.deadlines, d, type !== 'deadline.deleted');
}

// ---- Small helpers the widgets share ----

// "in 3 days", "in 5 h", "in 20 min", "2 days late"
export function relative(iso: string, now: Date): string {
	const mins = Math.round((new Date(iso).getTime() - now.getTime()) / 60_000);
	const late = mins < 0;
	const m = Math.abs(mins);
	let text: string;
	if (m < 60) text = `${m} min`;
	else if (m < 48 * 60) text = `${Math.round(m / 60)} h`;
	else text = `${Math.round(m / (24 * 60))} days`;
	return late ? `${text} late` : `in ${text}`;
}

// A clock that ticks every 30 s, for "in 20 min" texts. Use inside a component.
export function useNow(): { readonly value: Date } {
	let now = $state(new Date());
	$effect(() => {
		const t = setInterval(() => (now = new Date()), 30_000);
		return () => clearInterval(t);
	});
	return {
		get value() {
			return now;
		}
	};
}