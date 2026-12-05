// api.ts — the only place that talks to the Go server.
// Components call these functions; they never use fetch() directly.

import { getToken, clearToken } from './token';
import type { PlacedWidget } from './widgets/types.ts';

// ---- Types (mirror the JSON your Go server sends) ----

export type Device = {
	id: number;
	name: string;
	type: string; // "light" | "socket"
	driver: string; // "tuya" | "mock" | ...
};

export type LightState = {
	on: boolean;
	mode: 'white' | 'colour'; // which LEDs are on: real white, or RGB
	brightness: number; // 0-100
	temp: number; // 0 warm - 100 cool (white mode)
	r: number; // r, g, b: colour mode
	g: number;
	b: number;
};

export type DeviceWithState = {
	device: Device;
	state: LightState;
};

export type SceneAction = {
	device_id: number;
	power: boolean | null;
	temp?: number | null;
	brightness: number | null;
	color: { r: number; g: number; b: number } | null;
};

export type Scene = {
	id: number;
	name: string;
	actions: SceneAction[];
};

// Thrown when the server says 401, so the page can show the token screen again.
export class UnauthorizedError extends Error {}

// ---- The core: every request goes through here ----

async function apiFetch(path: string, options: RequestInit = {}): Promise<Response> {
	const res = await fetch(path, {
		...options,
		headers: {
			'Content-Type': 'application/json',
			Authorization: `Bearer ${getToken()}`,
			...options.headers
		}
	});

	if (res.status === 401) {
		clearToken();
		throw new UnauthorizedError('token invalid or revoked');
	}
	if (!res.ok) {
		// Your Go handlers put the reason in the body ("brightness must be 0-100", ...)
		throw new Error((await res.text()).trim() || `HTTP ${res.status}`);
	}
	return res;
}

// ---- Reading ----

export async function getDevices(): Promise<Device[]> {
	const res = await apiFetch('/api/devices');
	return res.json();
}

export async function getDevice(id: number): Promise<DeviceWithState> {
	const res = await apiFetch(`/api/devices/${id}`);
	return res.json();
}

export async function getScenes(): Promise<Scene[]> {
	const res = await apiFetch('/api/scenes');
	const data: Record<string, Scene> | Scene[] = await res.json();
	// The server returns a map keyed by name; turn it into a list sorted by id.
	const list = Array.isArray(data) ? data : Object.values(data);
	return list.sort((a, b) => a.id - b.id);
}

// ---- Commands ----

export async function setPower(id: number, on: boolean): Promise<void> {
	await apiFetch(`/api/devices/${id}/power`, {
		method: 'POST',
		body: JSON.stringify({ on })
	});
}

export async function setBrightness(id: number, pct: number): Promise<void> {
	await apiFetch(`/api/devices/${id}/brightness`, {
		method: 'POST',
		body: JSON.stringify({ pct })
	});
}

export async function setColor(id: number, r: number, g: number, b: number): Promise<void> {
	await apiFetch(`/api/devices/${id}/color`, {
		method: 'POST',
		body: JSON.stringify({ r, g, b })
	});
}

// White mode: the lamp's real white LEDs. 0 = warm, 100 = cool.
export async function setWhite(id: number, temp: number): Promise<void> {
	await apiFetch(`/api/devices/${id}/white`, {
		method: 'POST',
		body: JSON.stringify({ temp })
	});
}

export async function runScene(name: string): Promise<void> {
	await apiFetch(`/api/scenes/${encodeURIComponent(name)}/run`, { method: 'POST' });
}

// ---- Layouts ----

// Returns null if this page was never saved (the app then uses its default).
export async function getLayout(page: string): Promise<PlacedWidget[] | null> {
	try {
		const res = await apiFetch(`/api/layouts/${page}`);
		const data: { widgets: PlacedWidget[] } = await res.json();
		return data.widgets;
	} catch (e) {
		if (e instanceof Error && e.message === 'no saved layout') return null;
		throw e;
	}
}

export async function saveLayout(page: string, widgets: PlacedWidget[]): Promise<void> {
	await apiFetch(`/api/layouts/${page}`, {
		method: 'PUT',
		body: JSON.stringify({ widgets })
	});
}

// ---- Planner: to-dos ----

export type Todo = {
	id: number;
	title: string;
	notes: string;
	day: string | null; // "2026-11-30", or null = Someday
	done_at: string | null; // null = not done
	position: number;
};

// What PATCH accepts: send only what changes. someday: true → move to Someday.
export type TodoChanges = {
	title?: string;
	notes?: string;
	day?: string;
	someday?: boolean;
	done?: boolean;
	position?: number;
};

export async function getTodos(from: string, to: string): Promise<Todo[]> {
	const res = await apiFetch(`/api/todos?from=${from}&to=${to}`);
	return res.json();
}

export async function createTodo(title: string, day: string | null): Promise<Todo> {
	const res = await apiFetch('/api/todos', {
		method: 'POST',
		body: JSON.stringify({ title, day })
	});
	return res.json();
}

export async function updateTodo(id: number, changes: TodoChanges): Promise<Todo> {
	const res = await apiFetch(`/api/todos/${id}`, {
		method: 'PATCH',
		body: JSON.stringify(changes)
	});
	return res.json();
}

export async function deleteTodo(id: number): Promise<void> {
	await apiFetch(`/api/todos/${id}`, { method: 'DELETE' });
}

export async function carryOverTodos(): Promise<Todo[]> {
	const res = await apiFetch('/api/todos/carry-over', { method: 'POST' });
	return res.json();
}

// ---- Planner: calendar events + deadlines (used by the calendar, next step) ----

export type CalendarEvent = {
	id: number;
	title: string;
	notes: string;
	starts_at: string; // ISO timestamp
	ends_at: string;
	all_day: boolean;
	color: string; // "" or "#rrggbb"
};

export type Deadline = {
	id: number;
	title: string;
	notes: string;
	due_at: string; // ISO timestamp
	priority: 'low' | 'medium' | 'high';
	done_at: string | null;
};

export type EventInput = {
	title?: string;
	notes?: string;
	starts_at?: string;
	ends_at?: string;
	all_day?: boolean;
	color?: string;
};

export async function getEvents(from: string, to: string): Promise<CalendarEvent[]> {
	const res = await apiFetch(`/api/events?from=${from}&to=${to}`);
	return res.json();
}

export async function createEvent(input: EventInput): Promise<CalendarEvent> {
	const res = await apiFetch('/api/events', { method: 'POST', body: JSON.stringify(input) });
	return res.json();
}

export async function updateEvent(id: number, changes: EventInput): Promise<CalendarEvent> {
	const res = await apiFetch(`/api/events/${id}`, {
		method: 'PATCH',
		body: JSON.stringify(changes)
	});
	return res.json();
}

export async function deleteEvent(id: number): Promise<void> {
	await apiFetch(`/api/events/${id}`, { method: 'DELETE' });
}

export type DeadlineInput = {
	title?: string;
	notes?: string;
	due_at?: string;
	priority?: Deadline['priority'];
	done?: boolean;
};

export async function getDeadlines(): Promise<Deadline[]> {
	const res = await apiFetch('/api/deadlines');
	return res.json();
}

export async function createDeadline(input: DeadlineInput): Promise<Deadline> {
	const res = await apiFetch('/api/deadlines', { method: 'POST', body: JSON.stringify(input) });
	return res.json();
}

export async function updateDeadline(id: number, changes: DeadlineInput): Promise<Deadline> {
	const res = await apiFetch(`/api/deadlines/${id}`, {
		method: 'PATCH',
		body: JSON.stringify(changes)
	});
	return res.json();
}

export async function deleteDeadline(id: number): Promise<void> {
	await apiFetch(`/api/deadlines/${id}`, { method: 'DELETE' });
}

// ---- Push notifications ----

export type PushPrefs = { deadlines: boolean; events: boolean; morning: boolean };

export async function getPushKey(): Promise<string> {
	const res = await apiFetch('/api/push/key');
	return (await res.json()).key;
}

export async function savePushSubscription(sub: PushSubscriptionJSON, prefs: PushPrefs): Promise<void> {
	await apiFetch('/api/push/subscribe', {
		method: 'POST',
		body: JSON.stringify({ endpoint: sub.endpoint, keys: sub.keys, prefs })
	});
}

export async function deletePushSubscription(endpoint: string): Promise<void> {
	await apiFetch('/api/push/unsubscribe', { method: 'POST', body: JSON.stringify({ endpoint }) });
}

export async function sendTestPush(endpoint: string): Promise<void> {
	await apiFetch('/api/push/test', { method: 'POST', body: JSON.stringify({ endpoint }) });
}

// ---- App-wide settings (same for every device) ----

export type AppSettings = { light_alerts: boolean };

export async function getSettings(): Promise<AppSettings> {
	const res = await apiFetch('/api/settings');
	return res.json();
}

export async function updateSettings(changes: Partial<AppSettings>): Promise<AppSettings> {
	const res = await apiFetch('/api/settings', { method: 'PATCH', body: JSON.stringify(changes) });
	return res.json();
}

// ---- Jarvis ----

export async function sendVoice(text: string): Promise<{ understood: boolean; reply: string }> {
	const res = await apiFetch('/api/voice', { method: 'POST', body: JSON.stringify({ text }) });
	return res.json();
}