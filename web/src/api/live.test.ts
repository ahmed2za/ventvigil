import { backoff, connectLive, isLiveEvent } from "./live";
import { alert, reading } from "../testing/fixtures";

class FakeSocket {
  onopen: (() => void) | null = null;
  onmessage: ((m: MessageEvent) => void) | null = null;
  onclose: (() => void) | null = null;
  closed = false;
  constructor(
    readonly url: string,
    readonly protocols: string[],
  ) {}
  close() {
    this.closed = true;
    this.onclose?.();
  }
  message(data: string) {
    this.onmessage?.({ data } as MessageEvent);
  }
}

function setup() {
  const sockets: FakeSocket[] = [];
  const timers: { fn: () => void; ms: number }[] = [];
  const statuses: string[] = [];
  const events: unknown[] = [];
  let connected = 0;
  let lost = 0;
  const stop = connectLive(
    {
      onEvent: (e) => events.push(e),
      onStatus: (s) => statuses.push(s),
      onConnected: () => connected++,
      onLost: () => lost++,
    },
    {
      url: "ws://x/api/v1/events",
      token: "tok",
      makeSocket: (url, protocols) => {
        const s = new FakeSocket(url, protocols);
        sockets.push(s);
        return s as unknown as WebSocket;
      },
      schedule: (fn, ms) => timers.push({ fn, ms }),
      random: () => 1,
    },
  );
  return { sockets, timers, statuses, events, stop, connected: () => connected, lost: () => lost };
}

describe("connectLive", () => {
  it("authenticates by subprotocol and delivers valid events", () => {
    const t = setup();
    const ws = t.sockets[0]!;
    expect(ws.protocols).toEqual(["ventvigil.v1", "bearer.tok"]);
    ws.onopen?.();
    expect(t.connected()).toBe(1);
    ws.message(JSON.stringify({ type: "reading", reading: reading("d", 500) }));
    ws.message("not json");
    ws.message(JSON.stringify({ type: "mystery" }));
    expect(t.events).toHaveLength(1);
    expect(t.statuses).toEqual(["connecting", "open"]);
  });

  it("reconnects with growing delays and resets after success", () => {
    const t = setup();
    t.sockets[0]!.onclose?.();
    t.timers[0]!.fn();
    t.sockets[1]!.onclose?.();
    expect(t.timers.map((x) => x.ms)).toEqual([1000, 2000]);
    expect(t.lost()).toBe(2);
    t.timers[1]!.fn();
    t.sockets[2]!.onopen?.();
    t.sockets[2]!.onclose?.();
    expect(t.timers[2]!.ms).toBe(1000);
  });

  it("stops for good", () => {
    const t = setup();
    t.stop();
    expect(t.sockets[0]!.closed).toBe(true);
    expect(t.timers).toHaveLength(0);
    expect(t.lost()).toBe(0);
    expect(t.statuses.at(-1)).toBe("closed");
  });

  it("does not reopen after a scheduled retry once stopped", () => {
    const t = setup();
    t.sockets[0]!.onclose?.();
    t.stop();
    t.timers[0]!.fn();
    expect(t.sockets).toHaveLength(1);
  });
});

describe("backoff", () => {
  it("doubles up to 30 s with jitter", () => {
    expect(backoff(0, () => 1)).toBe(1000);
    expect(backoff(0, () => 0)).toBe(500);
    expect(backoff(10, () => 1)).toBe(30_000);
  });
});

describe("isLiveEvent", () => {
  it("accepts only well-formed events", () => {
    expect(isLiveEvent({ type: "alert.opened", alert: alert(1, "d", "co2") })).toBe(true);
    expect(isLiveEvent({ type: "alert.cleared" })).toBe(false);
    expect(isLiveEvent({ type: "reading", reading: null })).toBe(false);
    expect(isLiveEvent(null)).toBe(false);
    expect(isLiveEvent("x")).toBe(false);
  });
});
