import type { Alert, Device, LiveEvent, Overview, Reading, Room } from "./types";

export interface Session {
  token: string;
  expiresAt: string;
}

export interface State {
  session: Session | null;
  signInError: string | null;
  data: { status: "idle" | "loading" | "ready" | "error"; error: string | null };
  rooms: Room[];
  devices: Record<string, Device>;
  alerts: Alert[];
  live: "connecting" | "open" | "closed";
  selected: string | null;
  view: "plan" | "list" | "updates";
}

export type Action =
  | { type: "signedIn"; session: Session }
  | { type: "signInFailed"; error: string }
  | { type: "signedOut" }
  | { type: "loading" }
  | { type: "loaded"; overview: Overview }
  | { type: "loadFailed"; error: string }
  | { type: "live"; status: State["live"] }
  | { type: "event"; event: LiveEvent }
  | { type: "select"; room: string | null }
  | { type: "view"; view: State["view"] };

export function initialState(session: Session | null, view: State["view"] = "plan"): State {
  return {
    session,
    signInError: null,
    data: { status: "idle", error: null },
    rooms: [],
    devices: {},
    alerts: [],
    live: "closed",
    selected: null,
    view,
  };
}

export function reducer(state: State, action: Action): State {
  switch (action.type) {
    case "signedIn":
      return { ...state, session: action.session, signInError: null };
    case "signInFailed":
      return { ...state, signInError: action.error };
    case "signedOut":
      return initialState(null, state.view);
    case "loading":
      return { ...state, data: { status: "loading", error: null } };
    case "loaded": {
      const { rooms, devices, alerts } = action.overview;
      const selected = rooms.some((r) => r.id === state.selected) ? state.selected : null;
      return {
        ...state,
        data: { status: "ready", error: null },
        rooms,
        devices: Object.fromEntries(devices.map((d) => [d.id, d])),
        alerts,
        selected,
      };
    }
    case "loadFailed":
      return { ...state, data: { status: "error", error: action.error } };
    case "live":
      return { ...state, live: action.status };
    case "event":
      return applyEvent(state, action.event);
    case "select":
      return { ...state, selected: action.room };
    case "view":
      return { ...state, view: action.view };
  }
}

function applyEvent(state: State, e: LiveEvent): State {
  if (e.type === "reading") {
    return withDevice(state, e.reading.device, (d) =>
      isNewer(e.reading, d.latest)
        ? { ...d, latest: e.reading, offline: false, last_seen: e.reading.measured_at }
        : d,
    );
  }
  const a = e.alert;
  const alerts =
    e.type === "alert.opened"
      ? [...state.alerts.filter((x) => x.id !== a.id), a]
      : state.alerts.filter((x) => x.id !== a.id);
  const next = { ...state, alerts };
  if (a.metric !== "offline") return next;
  return withDevice(next, a.device, (d) => ({ ...d, offline: e.type === "alert.opened" }));
}

// Events for devices the overview has not loaded yet are dropped; the next
// overview load (on reconnect or registration) brings them in.
function withDevice(state: State, id: string, update: (d: Device) => Device): State {
  const d = state.devices[id];
  if (!d) return state;
  return { ...state, devices: { ...state.devices, [id]: update(d) } };
}

function isNewer(r: Reading, current: Reading | null): boolean {
  return current === null || Date.parse(r.measured_at) >= Date.parse(current.measured_at);
}
