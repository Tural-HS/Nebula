// A short two-tone chime for incoming notifications (ADR-0097), made with
// the Web Audio API: no audio file to load or cache. Browsers keep audio
// silent until the page has had a user gesture; a chime before that is
// skipped, which is fine for a background notice. People can turn it off
// (stored per browser).

const KEY = "nebula.notification-sound";

export function soundEnabled(): boolean {
  try {
    return localStorage.getItem(KEY) !== "off";
  } catch {
    return true;
  }
}

export function setSoundEnabled(on: boolean): void {
  try {
    localStorage.setItem(KEY, on ? "on" : "off");
  } catch {
    // private mode: the choice lasts for this page only
  }
}

let ctx: AudioContext | null = null;

/** One tone: start offset (s), frequency (Hz), length (s). */
type Note = readonly [number, number, number];

function play(notes: readonly Note[], type: OscillatorType, peak: number): void {
  if (!soundEnabled() || typeof window === "undefined" || !("AudioContext" in window)) return;
  try {
    ctx ??= new AudioContext();
    // Before the first user gesture the context stays suspended and the
    // sound is silently dropped (autoplay policy): never forced.
    if (ctx.state === "suspended") void ctx.resume();
    const now = ctx.currentTime;
    for (const [at, freq, len] of notes) {
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.type = type;
      osc.frequency.value = freq;
      const start = now + at;
      gain.gain.setValueAtTime(0.0001, start);
      gain.gain.exponentialRampToValueAtTime(peak, start + 0.015);
      gain.gain.exponentialRampToValueAtTime(0.0001, start + len);
      osc.connect(gain).connect(ctx.destination);
      osc.start(start);
      osc.stop(start + len + 0.05);
    }
  } catch {
    // no audio device or blocked: the toast alone still shows
  }
}

/** The usual notification: two soft rising sine tones. */
export const CHIME: readonly Note[] = [
  [0, 880, 0.35],
  [0.14, 1320, 0.35],
];

/**
 * A new member request (ADR-0119): a brighter "knock-knock" and a rising
 * third note, on a triangle wave, so it is told apart from the usual chime
 * without looking. Under a second long; same mute switch.
 */
export const REQUEST_CHIME: readonly Note[] = [
  [0, 784, 0.12],
  [0.15, 784, 0.12],
  [0.32, 1175, 0.18],
  [0.5, 1568, 0.4],
];

export function chime(): void {
  play(CHIME, "sine", 0.18);
}

export function requestChime(): void {
  play(REQUEST_CHIME, "triangle", 0.22);
}
