import type { LiveEvent } from "../domain/types";

export type LiveStatus = "connecting" | "open" | "closed";

export interface LiveHandlers {
  onEvent(e: LiveEvent): void;
  onStatus(s: LiveStatus): void;
  /** Called on every successful (re)connection: reload state missed while away. */
  onConnected(): void;
  /** Called when a connection fails or drops. */
  onLost(): void;
}

export interface LiveOptions {
  url: string;
  token: string;
  makeSocket?: (url: string, protocols: string[]) => WebSocket;
  schedule?: (fn: () => void, ms: number) => unknown;
  random?: () => number;
}

/** Exponential backoff from 1 s up to 30 s, with up to 50% jitter so clients do not reconnect in lockstep. */
export function backoff(attempt: number, random: () => number): number {
  const base = Math.min(30_000, 1000 * 2 ** attempt);
  return Math.round(base * (0.5 + random() / 2));
}

export function isLiveEvent(v: unknown): v is LiveEvent {
  if (typeof v !== "object" || v === null || !("type" in v)) return false;
  if (v.type === "reading")
    return "reading" in v && typeof v.reading === "object" && v.reading !== null;
  if (v.type === "alert.opened" || v.type === "alert.cleared") {
    return "alert" in v && typeof v.alert === "object" && v.alert !== null;
  }
  return false;
}

/**
 * Opens the live event stream and keeps it open. The token travels as a
 * WebSocket subprotocol, never in the URL. Returns a function that closes it
 * for good.
 */
export function connectLive(h: LiveHandlers, o: LiveOptions): () => void {
  const make = o.makeSocket ?? ((url, protocols) => new WebSocket(url, protocols));
  const schedule = o.schedule ?? ((fn, ms) => setTimeout(fn, ms));
  const random = o.random ?? Math.random;
  let attempt = 0;
  let stopped = false;
  let socket: WebSocket | null = null;

  const open = (): void => {
    if (stopped) return;
    h.onStatus("connecting");
    const ws = make(o.url, ["ventvigil.v1", `bearer.${o.token}`]);
    socket = ws;
    ws.onopen = () => {
      attempt = 0;
      h.onStatus("open");
      h.onConnected();
    };
    ws.onmessage = (m: MessageEvent) => {
      try {
        const data: unknown = JSON.parse(String(m.data));
        if (isLiveEvent(data)) h.onEvent(data);
      } catch {
        // A malformed frame is dropped; the stream itself is still good.
      }
    };
    ws.onclose = () => {
      socket = null;
      if (stopped) return;
      h.onStatus("closed");
      h.onLost();
      schedule(open, backoff(attempt++, random));
    };
  };

  open();
  return () => {
    stopped = true;
    socket?.close();
    h.onStatus("closed");
  };
}
