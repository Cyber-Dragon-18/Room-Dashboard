// popup.js — the window that opens when you click the extension icon.
// Loads everything in parallel, draws it, and redraws after each change.

import * as api from './api.js';

const $ = (id) => document.getElementById(id);

// ---------- helpers ----------

// Build an element: el('li', {class: 'x', onclick: fn}, child1, 'text', …)
function el(tag, attrs = {}, ...children) {
	const e = document.createElement(tag);
	for (const [k, v] of Object.entries(attrs)) {
		if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
		else if (k === 'style') e.style.cssText = v;
		else if (v !== false && v != null) e.setAttribute(k, v === true ? '' : v);
	}
	e.append(...children.filter((c) => c != null && c !== false));
	return e;
}

function showError(e) {
	if (e instanceof api.NotConfiguredError || e instanceof api.UnauthorizedError) {
		$('main').hidden = true;
		$('setup').hidden = false;
		$('setup-msg').textContent =
			e instanceof api.UnauthorizedError ? 'The token was refused. Paste a new one in settings.' : 'Not connected yet.';
		return;
	}
	$('error').hidden = false;
	$('error').textContent = e.message;
}

const refreshBadge = () => chrome.runtime.sendMessage({ type: 'refresh' }).catch(() => {});

// ---------- state ----------

let data = { todos: [], events: [], deadlines: [], lights: [], scenes: [] };

async function load() {
	const day = api.today();
	const [todos, events, deadlines, devices, scenes] = await Promise.all([
		api.getTodos(day, day),
		api.getEvents(day, day),
		api.getDeadlines(),
		api.getDevices(),
		api.getScenes()
	]);
	const lights = await Promise.all(devices.filter((d) => d.type === 'light').map((d) => api.getDevice(d.id)));
	data = { todos: todos.filter((t) => t.day === day), events, deadlines, lights, scenes };
	$('setup').hidden = true;
	$('main').hidden = false;
	render();
}

// ---------- drawing ----------

function render() {
	renderNext();
	renderTodos();
	renderLights();
}

function renderNext() {
	const now = new Date();
	const box = $('next');
	box.replaceChildren();

	const open = data.deadlines.filter((d) => !d.done_at).sort((a, b) => a.due_at.localeCompare(b.due_at));
	const next = open[0];
	if (next) {
		const hours = (new Date(next.due_at) - now) / 3600000;
		const c = hours < 24 ? 'var(--danger)' : hours < 72 ? 'var(--accent)' : 'var(--ok)';
		box.append(
			el('div', { class: 'deadline', style: `--c: ${c}` },
				el('div', { class: 'countdown' }, api.relative(next.due_at, now)),
				el('div', { class: 'title' }, `⚑ ${next.title}`),
				el('div', { class: 'muted' },
					new Date(next.due_at).toLocaleString('en-GB', { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }),
					` · ${next.priority}`),
				el('button', { style: 'margin-top: .4rem', onclick: () => act(() => api.updateDeadline(next.id, { done: true })) }, '✓ Done')
			)
		);
	} else {
		box.append(el('p', { class: 'muted', style: 'margin: 0' }, 'No deadlines. Enjoy it.'));
	}

	// Today's events that haven't ended yet
	const upcoming = data.events
		.filter((e) => e.all_day || new Date(e.ends_at) > now)
		.sort((a, b) => Number(b.all_day) - Number(a.all_day) || a.starts_at.localeCompare(b.starts_at));
	if (upcoming.length) {
		box.append(
			el('ul', { class: 'events' },
				...upcoming.slice(0, 4).map((e) => {
					const nowOn = !e.all_day && new Date(e.starts_at) <= now;
					return el('li', {},
						el('span', { class: 't' }, e.all_day ? 'all day' : api.timeOf(e.starts_at)),
						el('span', {}, e.title),
						nowOn ? el('b', { style: 'color: var(--accent)' }, 'now') : null);
				})
			)
		);
	}
}

function renderTodos() {
	const todos = [...data.todos].sort(
		(a, b) => Number(!!a.done_at) - Number(!!b.done_at) || a.position - b.position
	);
	const done = todos.filter((t) => t.done_at).length;
	$('todo-count').textContent = todos.length ? `${done}/${todos.length}` : '';
	$('todos').replaceChildren(
		...(todos.length
			? todos.map((t) =>
					el('li', { class: t.done_at ? 'done' : '' },
						el('button', { onclick: () => act(() => api.updateTodo(t.id, { done: !t.done_at })) },
							el('span', { class: 'check' }, t.done_at ? '✓' : ''),
							el('span', { class: 'label' }, t.title)))
				)
			: [el('li', { class: 'muted' }, 'Nothing for today 🎉')])
	);
}

function renderLights() {
	$('lights').replaceChildren(
		...data.lights.map(({ device, state }) => {
			const slider = el('input', { type: 'range', min: 1, max: 100, value: state.brightness, disabled: !state.on });
			// Send only when you let go of the slider (not on every pixel)
			slider.addEventListener('change', () => act(() => api.setBrightness(device.id, Number(slider.value))));
			return el('div', { class: 'light' },
				el('button', {
					class: `power ${state.on ? 'on' : ''}`,
					title: state.on ? 'Turn off' : 'Turn on',
					onclick: () => act(() => api.setPower(device.id, !state.on))
				}, '⏻'),
				el('span', { class: 'name' }, device.name),
				slider);
		})
	);
	$('scenes').replaceChildren(
		...data.scenes.map((s) =>
			el('button', { onclick: () => act(() => api.runScene(s.name), 2500) }, s.name[0].toUpperCase() + s.name.slice(1)))
	);
}

// Do a change, then reload (after a delay for Tuya scenes, which report state late)
async function act(fn, reloadDelay = 600) {
	try {
		await fn();
		setTimeout(() => load().catch(showError), reloadDelay);
		refreshBadge();
	} catch (e) {
		showError(e);
	}
}

// ---------- quick add ----------

let kind = 'todo';
const placeholders = {
	todo: 'Add a to-do for today…',
	event: 'Event title…',
	deadline: 'Deadline title…'
};

for (const b of document.querySelectorAll('.seg button')) {
	b.addEventListener('click', () => {
		kind = b.dataset.kind;
		document.querySelectorAll('.seg button').forEach((x) => x.classList.toggle('active', x === b));
		$('add-title').placeholder = placeholders[kind];
		$('add-when').hidden = kind === 'todo';
		$('add-priority').hidden = kind !== 'deadline';
		$('add-day').value = api.today();
		// Events: the next full hour. Deadlines: end of the day.
		const nextHour = String((new Date().getHours() + 1) % 24).padStart(2, '0') + ':00';
		$('add-time').value = kind === 'deadline' ? '23:59' : nextHour;
		$('add-title').focus();
	});
}

$('add').addEventListener('submit', async (e) => {
	e.preventDefault();
	const title = $('add-title').value.trim();
	if (!title) return;
	try {
		if (kind === 'todo') {
			await api.createTodo(title, api.today());
		} else if (kind === 'event') {
			await api.createEvent({ title, starts_at: api.toISO($('add-day').value, $('add-time').value) });
		} else {
			await api.createDeadline({
				title,
				due_at: api.toISO($('add-day').value, $('add-time').value),
				priority: $('add-priority').value
			});
		}
		$('add-title').value = '';
		await load();
		refreshBadge();
	} catch (err) {
		showError(err);
	}
});

// ---------- links ----------

$('open-options').addEventListener('click', () => chrome.runtime.openOptionsPage());
$('settings').addEventListener('click', (e) => {
	e.preventDefault();
	chrome.runtime.openOptionsPage();
});
$('open-app').addEventListener('click', async (e) => {
	e.preventDefault();
	const { server } = await api.getConfig();
	if (server) chrome.tabs.create({ url: server });
});

// ---------- go ----------

load().catch(showError);
