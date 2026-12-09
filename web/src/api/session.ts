import type { Session } from "../domain/state";

const KEY = "ventvigil.session";

export function loadSession(storage: Storage, now: number): Session | null {
  try {
    const raw = storage.getItem(KEY);
    if (!raw) return null;
    const s = JSON.parse(raw) as Partial<Session>;
    if (typeof s.token !== "string" || typeof s.expiresAt !== "string") return null;
    if (Date.parse(s.expiresAt) <= now) {
      storage.removeItem(KEY);
      return null;
    }
    return { token: s.token, expiresAt: s.expiresAt };
  } catch {
    return null;
  }
}

export function saveSession(storage: Storage, s: Session | null): void {
  if (s) storage.setItem(KEY, JSON.stringify(s));
  else storage.removeItem(KEY);
}
