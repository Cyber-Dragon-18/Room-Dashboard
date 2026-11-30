// calendar.svelte.ts — shared, live state of the month calendar:
// the events of the 6 weeks on screen, and the deadlines.

import { getEvents, getDeadlines, type CalendarEvent, type Deadline } from './api.ts';
import { addDays, fromDay, monthGrid, toDay } from './dates.ts';

export const calendar = $state({
	month: toDay(new Date(new Date().getFullYear(), new Date().getMonth(), 1)), // "YYYY-MM-01"
	events: [] as CalendarEvent[],
	deadlines: [] as Deadline[],
	selected: toDay(new Date()), // the day whose details are shown
	loading: false
});

// First and last day of the grid on screen
function gridRange(): { from: string; to: string } {
	const days = monthGrid(fromDay(calendar.month));
	return { from: days[0], to: days[41] };
}

export async function loadMonth(): Promise<void> {
	calendar.loading = true;
	try {
		const { from, to } = gridRange();
		const [events, deadlines] = await Promise.all([getEvents(from, to), getDeadlines()]);
		calendar.events = events;
		calendar.deadlines = deadlines;
	} finally {
		calendar.loading = false;
	}
}

export function goMonth(delta: number): void {
	const m = fromDay(calendar.month);
	const next = delta === 0 ? new Date() : new Date(m.getFullYear(), m.getMonth() + delta, 1);
	calendar.month = toDay(new Date(next.getFullYear(), next.getMonth(), 1));
	if (delta === 0) calendar.selected = toDay(new Date());
	loadMonth();
}

// Does an event touch this day? (local time; multi-day events touch several)
export function eventOnDay(e: CalendarEvent, day: string): boolean {
	const start = fromDay(day);
	const end = addDays(start, 1);
	return new Date(e.starts_at) < end && new Date(e.ends_at) >= start;
}

// Called from room.svelte.ts for event.* and deadline.* WebSocket messages
export function applyCalendarEvent(type: string, e: CalendarEvent): void {
	const i = calendar.events.findIndex((x) => x.id === e.id);
	const { from, to } = gridRange();
	const visible =
		new Date(e.starts_at) < addDays(fromDay(to), 1) && new Date(e.ends_at) >= fromDay(from);

	if (type === 'event.deleted' || !visible) {
		if (i !== -1) calendar.events.splice(i, 1);
	} else if (i === -1) {
		calendar.events.push(e);
	} else {
		calendar.events[i] = e;
	}
}

export function applyDeadlineEvent(type: string, d: Deadline): void {
	const i = calendar.deadlines.findIndex((x) => x.id === d.id);
	if (type === 'deadline.deleted') {
		if (i !== -1) calendar.deadlines.splice(i, 1);
	} else if (i === -1) {
		calendar.deadlines.push(d);
	} else {
		calendar.deadlines[i] = d;
	}
}