// api.js — talks to your Go server. Used by the popup, the options page and background.js.
//
// The server address and the token live in chrome.storage.local (set on the options page).
// The extension has permission for that one address, so the browser allows the requests
// (no CORS problems: extensions with host permission are allowed cross-site requests).

export class NotConfiguredError extends Error {}
export class UnauthorizedError extends Error {}

export async function getConfig() {
	const { server = '', token = '' } = await chrome.storage.local.get(['server', 'token']);
	return { server, token };
}

export async function api(path, options = {}) {
	const { server, token } = await getConfig();
	if (!server || !token) throw new NotConfiguredError('Not set up yet');

	const res = await fetch(server + path, {
		...options,
		headers: {
			'Content-Type': 'application/json',
			Authorization: `Bearer ${token}`,
			...options.headers
		}
	});
	if (res.status === 401) throw new UnauthorizedError('Token invalid or revoked');
	if (!res.ok) throw new Error((await res.text()).trim() || `HTTP ${res.status}`);
	return res.status === 204 ? null : res.json();
}

const post = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
const patch = (path, body) => api(path, { method: 'PATCH', body: JSON.stringify(body) });

// ---- Endpoints (same ones the web app uses) ----

export const getDevices = () => api('/api/devices');
export const getDevice = (id) => api(`/api/devices/${id}`);
export const setPower = (id, on) => post(`/api/devices/${id}/power`, { on });
export const setBrightness = (id, pct) => post(`/api/devices/${id}/brightness`, { pct });
export const getScenes = async () => {
	const data = await api('/api/scenes');
	const list = Array.isArray(data) ? data : Object.values(data);
	return list.sort((a, b) => a.id - b.id);
};
export const runScene = (name) => post(`/api/scenes/${encodeURIComponent(name)}/run`, {});

export const getTodos = (from, to) => api(`/api/todos?from=${from}&to=${to}`);
export const createTodo = (title, day) => post('/api/todos', { title, day });
export const updateTodo = (id, changes) => patch(`/api/todos/${id}`, changes);

export const getEvents = (from, to) => api(`/api/events?from=${from}&to=${to}`);
export const createEvent = (input) => post('/api/events', input);

export const getDeadlines = () => api('/api/deadlines');
export const createDeadline = (input) => post('/api/deadlines', input);
export const updateDeadline = (id, changes) => patch(`/api/deadlines/${id}`, changes);

// ---- Dates (local time; never toISOString() for a DAY, it would use UTC) ----

export function today() {
	const d = new Date();
	return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

// "2026-12-05" + "18:30" (local) → ISO timestamp for the server
export const toISO = (day, time) => new Date(`${day}T${time}`).toISOString();

export const timeOf = (iso) =>
	new Date(iso).toLocaleTimeString('pt-PT', { hour: '2-digit', minute: '2-digit' });

// "in 20 min", "in 3 h", "in 2 days", "2 h late"
export function relative(iso, now = new Date()) {
	const mins = Math.round((new Date(iso) - now) / 60000);
	const m = Math.abs(mins);
	const text = m < 60 ? `${m} min` : m < 48 * 60 ? `${Math.round(m / 60)} h` : `${Math.round(m / 1440)} days`;
	return mins < 0 ? `${text} late` : `in ${text}`;
}
