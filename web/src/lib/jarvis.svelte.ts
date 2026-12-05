// jarvis.svelte.ts — the ears and mouth of Jarvis (the brain is voice.go on the server).
//
//   microphone → Vosk (offline, in a Web Worker) → text
//   "jarvis …" heard → send the rest to POST /api/voice → speak the reply
//
// You can say it in one go ("jarvis study mode") or in two steps
// ("jarvis" … beep … "study mode"). The mic button does the same without the wake word.
//
// Settings are per device (localStorage): usually ON on the tablet, OFF elsewhere.

import type { Model, KaldiRecognizer } from 'vosk-browser';
import { sendVoice } from './api.ts';

const MODEL_URL = '/models/vosk-model-small-en-us-0.15.tar.gz';
const VOSK_URL = '/models/vosk.js'; // the library (~6 MB), served next to the model

// Load vosk.js only when Jarvis starts. It's not bundled with the app on purpose:
// devices that never use Jarvis never download it.
type VoskLib = typeof import('vosk-browser');
function loadVosk(): Promise<VoskLib> {
	const w = window as unknown as { Vosk?: VoskLib };
	if (w.Vosk) return Promise.resolve(w.Vosk);
	return new Promise((resolve, reject) => {
		const script = document.createElement('script');
		script.src = VOSK_URL;
		script.onload = () => (w.Vosk ? resolve(w.Vosk) : reject(new Error('vosk.js loaded but Vosk is missing')));
		script.onerror = () => reject(new Error(`could not load ${VOSK_URL}`));
		document.head.appendChild(script);
	});
}
const AWAKE_MS = 7000; // after "jarvis" (or the mic button), how long we wait for the command

export type JarvisSettings = {
	enabled: boolean; // listen for the wake word on this device
	wake: 'jarvis' | 'computer' | 'assistant';
	speak: boolean; // say replies out loud
};

// Vosk may hear "jarvis" slightly differently
const WAKE_ALIASES: Record<JarvisSettings['wake'], string[]> = {
	jarvis: ['jarvis', 'jervis', "jarvis's", 'jarvas', 'jarvus'],
	computer: ['computer'],
	assistant: ['assistant']
};

const KEY = 'jarvis-settings';

function loadSettings(): JarvisSettings {
	try {
		return { enabled: false, wake: 'jarvis', speak: true, ...JSON.parse(localStorage.getItem(KEY) ?? '{}') };
	} catch {
		return { enabled: false, wake: 'jarvis', speak: true };
	}
}

export const jarvis = $state({
	settings: loadSettings(),
	// off → loading → listening ⇄ awake → thinking → (speaking) → listening
	status: 'off' as 'off' | 'loading' | 'listening' | 'awake' | 'thinking' | 'speaking' | 'error',
	partial: '', // words while you're still talking
	heard: '', // the command that was sent
	reply: '', // Jarvis's answer
	error: '',
	needsTap: false // the browser wants a tap before audio can start
});

export function saveJarvisSettings(): void {
	try {
		localStorage.setItem(KEY, JSON.stringify(jarvis.settings));
	} catch {
		/* not important */
	}
}

// ---------------------------------------------------------------------------
// Engine
// ---------------------------------------------------------------------------

let model: Model | null = null;
let recognizer: KaldiRecognizer | null = null;
let audio: AudioContext | null = null;
let stream: MediaStream | null = null;
let processor: ScriptProcessorNode | null = null;
let muted = false; // true while Jarvis speaks, so it doesn't hear itself
let awakeUntil = 0;
let awakeTimer: ReturnType<typeof setTimeout> | undefined;
let clearTimer: ReturnType<typeof setTimeout> | undefined;

export async function startJarvis(): Promise<void> {
	if (jarvis.status !== 'off' && jarvis.status !== 'error') return;
	jarvis.status = 'loading';
	jarvis.error = '';
	try {
		// Is the model really there? (A missing file comes back as the app's index.html.)
		const head = await fetch(MODEL_URL, { method: 'HEAD' });
		if (!head.ok || (head.headers.get('content-type') ?? '').includes('text/html')) {
			throw new Error(`the speech model isn't on the server (${MODEL_URL})`);
		}

		// Loaded only when needed: the library is ~6 MB, the model ~40 MB (both cached after the first time)
		const { createModel } = await loadVosk();
		model = await withTimeout(createModel(MODEL_URL), 120_000, 'loading the speech model took too long');

		stream = await navigator.mediaDevices.getUserMedia({
			audio: { echoCancellation: true, noiseSuppression: true, channelCount: 1 }
		});
		audio = new AudioContext();
		recognizer = new model.KaldiRecognizer(audio.sampleRate);
		recognizer.on('partialresult', (m) => {
			if ('result' in m && 'partial' in m.result) onPartial(m.result.partial);
		});
		recognizer.on('result', (m) => {
			if ('result' in m && 'text' in m.result) onFinal(m.result.text);
		});

		// Feed the microphone to Vosk in chunks of 4096 samples
		const source = audio.createMediaStreamSource(stream);
		processor = audio.createScriptProcessor(4096, 1, 1);
		processor.onaudioprocess = (e) => {
			if (!muted && recognizer) recognizer.acceptWaveform(e.inputBuffer);
		};
		source.connect(processor);
		processor.connect(audio.destination); // (outputs silence; Chrome needs it connected to run)

		// Browsers may start audio "suspended" until the user taps the page
		if (audio.state === 'suspended') {
			jarvis.needsTap = true;
			window.addEventListener('pointerdown', resumeAudio);
		}
		jarvis.status = 'listening';
	} catch (e) {
		await stopJarvis();
		jarvis.status = 'error';
		jarvis.error =
			e instanceof DOMException && e.name === 'NotAllowedError'
				? 'Microphone permission was denied.'
				: `Couldn't start Jarvis: ${e instanceof Error ? e.message : String(e)}`;
	}
}

function withTimeout<T>(p: Promise<T>, ms: number, message: string): Promise<T> {
	return Promise.race([p, new Promise<T>((_, reject) => setTimeout(() => reject(new Error(message)), ms))]);
}

function resumeAudio() {
	audio?.resume().then(() => {
		jarvis.needsTap = false;
		window.removeEventListener('pointerdown', resumeAudio);
	});
}

export async function stopJarvis(): Promise<void> {
	window.removeEventListener('pointerdown', resumeAudio);
	clearTimeout(awakeTimer);
	processor?.disconnect();
	stream?.getTracks().forEach((t) => t.stop());
	recognizer?.remove();
	model?.terminate();
	await audio?.close().catch(() => {});
	processor = null;
	stream = null;
	recognizer = null;
	model = null;
	audio = null;
	jarvis.status = 'off';
	jarvis.partial = '';
	jarvis.needsTap = false;
}

// The mic button: start if needed, then listen for a command without the wake word
export async function pushToTalk(): Promise<void> {
	if (jarvis.status === 'off' || jarvis.status === 'error') await startJarvis();
	if (jarvis.status !== 'listening' && jarvis.status !== 'awake') return;
	resumeAudio();
	wakeUp();
}

// ---------------------------------------------------------------------------
// Wake word + command
// ---------------------------------------------------------------------------

const isWake = (w: string) => WAKE_ALIASES[jarvis.settings.wake].includes(w);

function wakeUp() {
	awakeUntil = Date.now() + AWAKE_MS;
	jarvis.status = 'awake';
	jarvis.heard = '';
	jarvis.reply = '';
	clearTimeout(clearTimer);
	beep();
	clearTimeout(awakeTimer);
	awakeTimer = setTimeout(() => {
		if (jarvis.status === 'awake') {
			jarvis.status = 'listening';
			jarvis.partial = '';
		}
	}, AWAKE_MS);
}

function onPartial(text: string) {
	if (!text) return;
	const words = text.split(' ');
	const i = words.findIndex(isWake);
	if (jarvis.status === 'awake') {
		jarvis.partial = (i >= 0 ? words.slice(i + 1) : words).join(' ');
	} else if (jarvis.status === 'listening' && i >= 0) {
		wakeUp(); // react as soon as the wake word is heard, before the sentence ends
		jarvis.partial = words.slice(i + 1).join(' ');
	}
}

function onFinal(text: string) {
	jarvis.partial = '';
	if (!text || jarvis.status === 'thinking' || jarvis.status === 'speaking') return;

	const words = text.split(' ');
	const i = words.findIndex(isWake);
	let command = '';

	if (i >= 0) {
		command = words.slice(i + 1).join(' ');
		if (!command) {
			// Only "jarvis" → wait for the command in the next sentence
			if (jarvis.status !== 'awake') wakeUp();
			return;
		}
	} else if (jarvis.status === 'awake' && Date.now() < awakeUntil) {
		command = text;
	} else {
		return; // talk that wasn't for Jarvis
	}
	handle(command);
}

async function handle(command: string) {
	clearTimeout(awakeTimer);
	jarvis.status = 'thinking';
	jarvis.heard = command;
	try {
		const res = await sendVoice(command);
		jarvis.reply = res.reply;
	} catch (e) {
		jarvis.reply = e instanceof Error ? e.message : 'Something went wrong.';
	}
	await say(jarvis.reply);
	jarvis.status = 'listening';
	// Leave the bubble on screen a few seconds, then clear it
	clearTimeout(clearTimer);
	clearTimer = setTimeout(() => {
		if (jarvis.status === 'listening') {
			jarvis.heard = '';
			jarvis.reply = '';
		}
	}, 6000);
}

// ---------------------------------------------------------------------------
// Voice out
// ---------------------------------------------------------------------------

function say(text: string): Promise<void> {
	if (!jarvis.settings.speak || !('speechSynthesis' in window) || !text) return Promise.resolve();
	return new Promise((resolve) => {
		const u = new SpeechSynthesisUtterance(text);
		u.lang = 'en-GB';
		const voice = speechSynthesis.getVoices().find((v) => v.lang.startsWith('en-GB'));
		if (voice) u.voice = voice;
		jarvis.status = 'speaking';
		muted = true;
		const done = () => {
			muted = false;
			resolve();
		};
		u.onend = done;
		u.onerror = done;
		speechSynthesis.cancel();
		speechSynthesis.speak(u);
		setTimeout(done, 15000); // never get stuck muted
	});
}

// A short soft "ding" so you know Jarvis is listening
function beep() {
	if (!audio || audio.state !== 'running') return;
	const osc = audio.createOscillator();
	const gain = audio.createGain();
	osc.frequency.value = 880;
	gain.gain.setValueAtTime(0.0001, audio.currentTime);
	gain.gain.exponentialRampToValueAtTime(0.15, audio.currentTime + 0.02);
	gain.gain.exponentialRampToValueAtTime(0.0001, audio.currentTime + 0.25);
	osc.connect(gain).connect(audio.destination);
	osc.start();
	osc.stop(audio.currentTime + 0.3);
}