// dates.ts — small date helpers for the planner.
//
// IMPORTANT: never use toISOString() for a DAY. It converts to UTC first, so
// late at night it can give you the wrong day. These helpers use local time.

// Date → "2026-11-30" (local)
export function toDay(d: Date): string {
	const y = d.getFullYear();
	const m = String(d.getMonth() + 1).padStart(2, '0');
	const day = String(d.getDate()).padStart(2, '0');
	return `${y}-${m}-${day}`;
}

// "2026-11-30" → Date at local midnight
export function fromDay(s: string): Date {
	const [y, m, d] = s.split('-').map(Number);
	return new Date(y, m - 1, d);
}

export function addDays(d: Date, n: number): Date {
	const copy = new Date(d);
	copy.setDate(copy.getDate() + n); // handles month/year ends and DST
	return copy;
}

// The Monday of the week containing d
export function startOfWeek(d: Date): Date {
	const day = (d.getDay() + 6) % 7; // getDay: 0 = Sunday → make Monday = 0
	const monday = addDays(d, -day);
	monday.setHours(0, 0, 0, 0);
	return monday;
}

export function today(): string {
	return toDay(new Date());
}