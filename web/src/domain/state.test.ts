import { alert, device, reading, T0 } from "../testing/fixtures";
import { initialState, reducer, type State } from "./state";

const session = { token: "t", expiresAt: "2026-12-15T00:00:00Z" };

function loaded(): State {
  return reducer(initialState(session), {
    type: "loaded",
    overview: {
      rooms: [{ id: "bedroom", name: "Bedroom" }],
      devices: [device("vv-1", "bedroom", reading("vv-1", 600))],
      alerts: [],
    },
  });
}

describe("reducer", () => {
  it("tracks sign-in and sign-out", () => {
    let s = reducer(initialState(null), { type: "signInFailed", error: "nope" });
    expect(s.signInError).toBe("nope");
    s = reducer(s, { type: "signedIn", session });
    expect(s.session).toEqual(session);
    expect(s.signInError).toBeNull();
    s = reducer(loaded(), { type: "signedOut" });
    expect(s).toEqual(initialState(null));
  });

  it("moves through loading states", () => {
    let s = reducer(initialState(session), { type: "loading" });
    expect(s.data.status).toBe("loading");
    s = reducer(s, { type: "loadFailed", error: "down" });
    expect(s.data).toEqual({ status: "error", error: "down" });
    expect(loaded().data.status).toBe("ready");
    expect(loaded().devices["vv-1"]?.latest?.values.co2.value).toBe(600);
  });

  it("keeps the selection only while the room exists", () => {
    let s = reducer(loaded(), { type: "select", room: "bedroom" });
    s = reducer(s, {
      type: "loaded",
      overview: { rooms: [{ id: "bedroom", name: "B" }], devices: [], alerts: [] },
    });
    expect(s.selected).toBe("bedroom");
    s = reducer(s, { type: "loaded", overview: { rooms: [], devices: [], alerts: [] } });
    expect(s.selected).toBeNull();
  });

  it("applies newer readings and ignores older ones", () => {
    let s = reducer(loaded(), {
      type: "event",
      event: { type: "reading", reading: reading("vv-1", 900, "2026-12-08T12:01:00Z") },
    });
    expect(s.devices["vv-1"]?.latest?.values.co2.value).toBe(900);
    s = reducer(s, {
      type: "event",
      event: { type: "reading", reading: reading("vv-1", 100, T0) },
    });
    expect(s.devices["vv-1"]?.latest?.values.co2.value).toBe(900);
  });

  it("drops events for unknown devices", () => {
    const before = loaded();
    const after = reducer(before, {
      type: "event",
      event: { type: "reading", reading: reading("vv-9", 900) },
    });
    expect(after).toBe(before);
  });

  it("opens and clears alerts, and tracks offline", () => {
    const off = alert(7, "vv-1", "offline", 0);
    let s = reducer(loaded(), { type: "event", event: { type: "alert.opened", alert: off } });
    s = reducer(s, { type: "event", event: { type: "alert.opened", alert: off } });
    expect(s.alerts).toHaveLength(1);
    expect(s.devices["vv-1"]?.offline).toBe(true);
    s = reducer(s, {
      type: "event",
      event: { type: "alert.cleared", alert: { ...off, cleared_at: T0 } },
    });
    expect(s.alerts).toHaveLength(0);
    expect(s.devices["vv-1"]?.offline).toBe(false);

    const co2 = alert(8, "vv-1", "co2");
    s = reducer(s, { type: "event", event: { type: "alert.opened", alert: co2 } });
    expect(s.alerts).toEqual([co2]);
    expect(s.devices["vv-1"]?.offline).toBe(false);
  });

  it("records view, selection and live status", () => {
    let s = reducer(loaded(), { type: "view", view: "list" });
    s = reducer(s, { type: "live", status: "open" });
    s = reducer(s, { type: "select", room: "bedroom" });
    expect([s.view, s.live, s.selected]).toEqual(["list", "open", "bedroom"]);
    expect(reducer(s, { type: "signedOut" }).view).toBe("list");
  });
});
