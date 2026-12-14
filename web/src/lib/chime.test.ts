// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { CHIME, REQUEST_CHIME, chime, requestChime, setSoundEnabled } from "./chime";

// A minimal Web Audio stand-in: records the oscillators started.
const started: { type: string; freq: number }[] = [];
class FakeParam {
  value = 0;
  setValueAtTime() { return this; }
  exponentialRampToValueAtTime() { return this; }
}
class FakeNode {
  connect(n: unknown) { return n; }
}
class FakeOsc extends FakeNode {
  type = "sine";
  frequency = new FakeParam();
  start() { started.push({ type: this.type, freq: this.frequency.value }); }
  stop() { /* nothing to stop */ }
}
class FakeContext {
  static created = 0;
  state = "running";
  currentTime = 0;
  destination = new FakeNode();
  constructor() { FakeContext.created++; }
  resume() { return Promise.resolve(); }
  createOscillator() { return new FakeOsc(); }
  createGain() { return Object.assign(new FakeNode(), { gain: new FakeParam() }); }
}

beforeEach(() => {
  started.length = 0;
  localStorage.clear();
  vi.stubGlobal("AudioContext", FakeContext);
});
afterEach(() => {
  vi.unstubAllGlobals();
});

describe("chime", () => {
  it("the request sound is its own: other notes, another wave, under a second", () => {
    expect(REQUEST_CHIME.map(([, f]) => f)).not.toEqual(CHIME.map(([, f]) => f));
    expect(REQUEST_CHIME.length).toBeGreaterThan(CHIME.length);
    const end = Math.max(...REQUEST_CHIME.map(([at, , len]) => at + len));
    expect(end).toBeLessThan(1);

    requestChime();
    expect(started.map((s) => s.type)).toEqual(REQUEST_CHIME.map(() => "triangle"));
    expect(started.map((s) => s.freq)).toEqual(REQUEST_CHIME.map(([, f]) => f));
    started.length = 0;
    chime();
    expect(started.map((s) => s.type)).toEqual(CHIME.map(() => "sine"));
  });

  it("the mute switch silences both", () => {
    setSoundEnabled(false);
    chime();
    requestChime();
    expect(started).toEqual([]);
    setSoundEnabled(true);
    requestChime();
    expect(started.length).toBe(REQUEST_CHIME.length);
  });
});
