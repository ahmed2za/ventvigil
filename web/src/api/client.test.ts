import { ApiError, createClient } from "./client";

function fakeFetch(status: number, body: unknown) {
  const calls: { url: string; init: RequestInit }[] = [];
  const f = (url: string, init: RequestInit) => {
    calls.push({ url, init });
    return Promise.resolve(new Response(status === 204 ? null : JSON.stringify(body), { status }));
  };
  return { f: f as unknown as typeof fetch, calls };
}

describe("client", () => {
  it("signs in without a token and maps the response", async () => {
    const { f, calls } = fakeFetch(201, { token: "abc", expires_at: "2026-12-15T00:00:00Z" });
    const c = createClient(
      () => null,
      () => {},
      f,
    );
    await expect(c.signIn("a@b.co", "pw")).resolves.toEqual({
      token: "abc",
      expiresAt: "2026-12-15T00:00:00Z",
    });
    expect(calls[0]?.init.headers).toEqual({ "Content-Type": "application/json" });
    expect(calls[0]?.init.body).toBe(JSON.stringify({ email: "a@b.co", password: "pw" }));
  });

  it("sends the bearer token and builds the history query", async () => {
    const { f, calls } = fakeFetch(200, { readings: [] });
    const c = createClient(
      () => "tok",
      () => {},
      f,
    );
    await c.history("vv-1", new Date("2026-12-08T00:00:00.123Z"), new Date("2026-12-08T12:00:00Z"));
    expect(calls[0]?.url).toBe(
      "/api/v1/devices/vv-1/readings?from=2026-12-08T00%3A00%3A00Z&to=2026-12-08T12%3A00%3A00Z",
    );
    expect(calls[0]?.init.headers).toEqual({ Authorization: "Bearer tok" });
  });

  const signedIn = (f: typeof fetch) =>
    createClient(
      () => "tok",
      () => {},
      f,
    );

  it("sends an image as it is", async () => {
    const { f, calls } = fakeFetch(201, { version: "1.1.0" });
    const image = new Blob(["bin"]);
    await expect(signedIn(f).uploadFirmware(image)).resolves.toEqual({ version: "1.1.0" });
    expect(calls[0]?.init.body).toBe(image);
    expect(calls[0]?.init.headers).toMatchObject({ "Content-Type": "application/octet-stream" });
  });

  it("lists releases", async () => {
    const { f } = fakeFetch(200, { releases: [{ version: "1.1.0" }] });
    await expect(signedIn(f).releases()).resolves.toEqual([{ version: "1.1.0" }]);
  });

  it("starts, advances and halts a rollout, and revokes a device", async () => {
    const { f, calls } = fakeFetch(200, {});
    const c = signedIn(f);
    await c.startRollout("1.1.0", 2);
    await c.advanceRollout();
    await c.haltRollout();
    await c.revoke("vv-1");
    expect(calls.map((x) => `${x.init.method} ${x.url}`)).toEqual([
      "POST /api/v1/rollout",
      "POST /api/v1/rollout/advance",
      "POST /api/v1/rollout/halt",
      "POST /api/v1/devices/vv-1/revoke",
    ]);
    expect(calls[0]?.init.body).toBe(JSON.stringify({ version: "1.1.0", budget: 2 }));
  });

  it("takes a missing rollout for none, but not other errors", async () => {
    await expect(signedIn(fakeFetch(200, { percent: 10 }).f).rollout()).resolves.toEqual({
      percent: 10,
    });
    await expect(signedIn(fakeFetch(404, { error: "not found" }).f).rollout()).resolves.toBeNull();
    await expect(signedIn(fakeFetch(500, { error: "x" }).f).rollout()).rejects.toThrow("x");
  });

  it("handles 204", async () => {
    const { f } = fakeFetch(204, null);
    await expect(
      createClient(
        () => "tok",
        () => {},
        f,
      ).signOut(),
    ).resolves.toBeUndefined();
  });

  it("reports the server's error and signs out on 401", async () => {
    let signedOut = false;
    const { f } = fakeFetch(401, { error: "invalid or expired credentials" });
    const c = createClient(
      () => "tok",
      () => (signedOut = true),
      f,
    );
    await expect(c.overview()).rejects.toEqual(new ApiError(401, "invalid or expired credentials"));
    expect(signedOut).toBe(true);
  });

  it("does not sign out on a failed sign-in", async () => {
    let signedOut = false;
    const { f } = fakeFetch(401, { error: "x" });
    await expect(
      createClient(
        () => null,
        () => (signedOut = true),
        f,
      ).signIn("a", "b"),
    ).rejects.toThrow("x");
    expect(signedOut).toBe(false);
  });

  it("falls back to a generic message", async () => {
    const { f } = fakeFetch(502, "<html>");
    await expect(
      createClient(
        () => "t",
        () => {},
        f,
      ).overview(),
    ).rejects.toThrow("Request failed (502)");
  });

  it("explains a network failure", async () => {
    const f = (() => Promise.reject(new TypeError("fetch failed"))) as unknown as typeof fetch;
    await expect(
      createClient(
        () => "t",
        () => {},
        f,
      ).overview(),
    ).rejects.toMatchObject({ status: 0 });
  });
});
