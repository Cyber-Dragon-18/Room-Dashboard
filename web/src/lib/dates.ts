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

// "2026-11-30" + "14:30" (local) → ISO timestamp for the API ("2026-11-30T14:30:00.000Z")
export function toISO(day: string, time: string): string {
	return new Date(`${day}T${time}`).toISOString();
}

// ISO timestamp → local "HH:MM"
export function timeOf(iso: string): string {
	const d = new Date(iso);
	return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}

// ISO timestamp → local "YYYY-MM-DD"
export function dayOf(iso: string): string {
	return toDay(new Date(iso));
}

// The 42 days (6 weeks, Monday first) shown for the month containing `month`
export function monthGrid(month: Date): string[] {
	const first = new Date(month.getFullYear(), month.getMonth(), 1);
	const start = startOfWeek(first);
	return Array.from({ length: 42 }, (_, i) => toDay(addDays(start, i)));
}