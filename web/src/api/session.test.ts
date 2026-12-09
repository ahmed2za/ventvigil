import { loadSession, saveSession } from "./session";

const now = Date.parse("2026-12-08T12:00:00Z");

describe("session storage", () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it("round-trips a live session", () => {
    const s = { token: "t", expiresAt: "2026-12-09T00:00:00Z" };
    saveSession(localStorage, s);
    expect(loadSession(localStorage, now)).toEqual(s);
    saveSession(localStorage, null);
    expect(loadSession(localStorage, now)).toBeNull();
  });

  it("drops expired or malformed sessions", () => {
    saveSession(localStorage, { token: "t", expiresAt: "2026-12-08T11:00:00Z" });
    expect(loadSession(localStorage, now)).toBeNull();
    expect(localStorage.length).toBe(0);
    localStorage.setItem("ventvigil.session", "{not json");
    expect(loadSession(localStorage, now)).toBeNull();
    localStorage.setItem("ventvigil.session", JSON.stringify({ token: 1 }));
    expect(loadSession(localStorage, now)).toBeNull();
  });
});
