import type { Overview, Reading, Release, Rollout } from "../domain/types";
import type { Session } from "../domain/state";

export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
  }
}

export interface Client {
  signIn(email: string, password: string): Promise<Session>;
  signOut(): Promise<void>;
  overview(): Promise<Overview>;
  history(device: string, from: Date, to: Date): Promise<Reading[]>;
  revoke(device: string): Promise<void>;
  releases(): Promise<Release[]>;
  uploadFirmware(image: Blob): Promise<Release>;
  /** The latest rollout, if there ever was one. */
  rollout(): Promise<Rollout | null>;
  startRollout(version: string, budget: number): Promise<Rollout>;
  advanceRollout(): Promise<Rollout>;
  haltRollout(): Promise<Rollout>;
}

/**
 * A thin fetch wrapper. getToken reads the current session; onUnauthorized
 * runs when the server rejects it, so an expired session signs the user out.
 */
export function createClient(
  getToken: () => string | null,
  onUnauthorized: () => void,
  fetchImpl: typeof fetch = fetch,
): Client {
  async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
    const headers: Record<string, string> = {};
    const token = getToken();
    if (token) headers.Authorization = `Bearer ${token}`;
    const binary = body instanceof Blob;
    if (body !== undefined)
      headers["Content-Type"] = binary ? "application/octet-stream" : "application/json";
    let res: Response;
    try {
      res = await fetchImpl(path, {
        method,
        headers,
        ...(body === undefined ? {} : { body: binary ? body : JSON.stringify(body) }),
      });
    } catch {
      throw new ApiError(0, "Cannot reach the server. Check your connection.");
    }
    if (res.status === 204) return undefined as T;
    const data: unknown = await res.json().catch(() => null);
    if (!res.ok) {
      if (res.status === 401 && token) onUnauthorized();
      const msg =
        typeof data === "object" &&
        data !== null &&
        "error" in data &&
        typeof data.error === "string"
          ? data.error
          : `Request failed (${res.status})`;
      throw new ApiError(res.status, msg);
    }
    return data as T;
  }

  return {
    async signIn(email, password) {
      const r = await call<{ token: string; expires_at: string }>("POST", "/api/v1/sessions", {
        email,
        password,
      });
      return { token: r.token, expiresAt: r.expires_at };
    },
    signOut: () => call<undefined>("DELETE", "/api/v1/sessions"),
    overview: () => call<Overview>("GET", "/api/v1/overview"),
    async history(device, from, to) {
      const q = new URLSearchParams({ from: iso(from), to: iso(to) });
      const r = await call<{ readings: Reading[] }>(
        "GET",
        `/api/v1/devices/${encodeURIComponent(device)}/readings?${q.toString()}`,
      );
      return r.readings;
    },
    revoke: (device) =>
      call<undefined>("POST", `/api/v1/devices/${encodeURIComponent(device)}/revoke`),
    async releases() {
      return (await call<{ releases: Release[] }>("GET", "/api/v1/firmware")).releases;
    },
    uploadFirmware: (image) => call<Release>("POST", "/api/v1/firmware", image),
    async rollout() {
      try {
        return await call<Rollout>("GET", "/api/v1/rollout");
      } catch (e) {
        if (e instanceof ApiError && e.status === 404) return null;
        throw e;
      }
    },
    startRollout: (version, budget) =>
      call<Rollout>("POST", "/api/v1/rollout", { version, budget }),
    advanceRollout: () => call<Rollout>("POST", "/api/v1/rollout/advance"),
    haltRollout: () => call<Rollout>("POST", "/api/v1/rollout/halt"),
  };
}

// The API takes RFC 3339 without fractional seconds.
const iso = (d: Date): string => d.toISOString().replace(/\.\d{3}Z$/, "Z");
