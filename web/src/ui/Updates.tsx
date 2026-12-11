import { useCallback, useEffect, useRef, useState, type SyntheticEvent } from "react";
import type { Client } from "../api/client";
import { age, formatSize } from "../domain/format";
import { nextStage, outcomeText, STAGES, stateText } from "../domain/rollout";
import type { Device, Outcome, Release, Room, Rollout } from "../domain/types";
import { StateSymbol } from "./Symbol";

const REFRESH_MS = 5_000;

const SYMBOL = { pending: "offline", updated: "good", failed: "bad" } as const satisfies Record<
  Outcome,
  string
>;

interface Props {
  client: Client;
  devices: Record<string, Device>;
  rooms: Room[];
  now: number;
}

interface Data {
  releases: Release[];
  rollout: Rollout | null;
}

const message = (e: unknown): string => (e instanceof Error ? e.message : "Something went wrong.");

/** Uploads firmware and rolls it out to the sensors. */
export function Updates({ client, devices, rooms, now }: Props) {
  const [data, setData] = useState<Data | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [uploaded, setUploaded] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const image = useRef<HTMLInputElement>(null);

  const refresh = useCallback(async () => {
    try {
      const [releases, rollout] = await Promise.all([client.releases(), client.rollout()]);
      setData({ releases, rollout });
      setLoadError(null);
    } catch (e) {
      setLoadError(message(e));
    }
  }, [client]);

  useEffect(() => {
    void Promise.resolve().then(refresh);
    const id = setInterval(() => void refresh(), REFRESH_MS);
    return () => {
      clearInterval(id);
    };
  }, [refresh]);

  async function act(fn: () => Promise<unknown>) {
    setBusy(true);
    setError(null);
    setUploaded(null);
    try {
      await fn();
    } catch (e) {
      setError(message(e));
    }
    await refresh();
    setBusy(false);
  }

  function start(e: SyntheticEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    const version = form.get("version");
    if (typeof version !== "string") return;
    void act(() => client.startRollout(version, Number(form.get("budget"))));
  }

  function upload(e: SyntheticEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const file = image.current?.files?.[0];
    if (!file) return;
    void act(async () => {
      const release = await client.uploadFirmware(file);
      form.reset();
      setUploaded(release.version);
    });
  }

  if (!data) {
    return loadError ? (
      <div className="notice" role="alert">
        <p>Could not load the updates: {loadError}</p>
        <button type="button" className="btn" onClick={() => void refresh()}>
          Try again
        </button>
      </div>
    ) : (
      <p className="notice" aria-busy="true">
        Loading updates...
      </p>
    );
  }

  const { releases, rollout } = data;
  const running = rollout?.state === "running";
  const next = rollout && nextStage(rollout.percent);
  const newest = releases[0];
  const roomName = (id: string) => {
    const room = devices[id]?.room;
    return rooms.find((r) => r.id === room)?.name ?? "No room";
  };

  return (
    <div className="panel updates">
      {(error ?? loadError) && (
        <section>
          <p className="error" role="alert">
            {error ?? loadError}
          </p>
        </section>
      )}

      <section aria-labelledby="rollout-title">
        {rollout ? (
          <>
            <div className="card-head">
              <h2 id="rollout-title">Version {rollout.version}</h2>
              <span className={`state ${rollout.state === "halted" ? "lvl-bad" : ""}`}>
                {stateText(rollout.state)}
              </span>
            </div>
            <p className="meta">Started {age(rollout.started_at, now)}</p>
            <ol className="stages" aria-label="Share of the sensors">
              {STAGES.map((s) => (
                <li key={s} aria-current={s === rollout.percent ? "step" : undefined}>
                  <span className="num">{s}%</span>
                </li>
              ))}
            </ol>
            <table className="table">
              <caption className="sr-only">Sensors in this rollout</caption>
              <thead>
                <tr>
                  <th scope="col">Room</th>
                  <th scope="col" className="wide">
                    Sensor
                  </th>
                  <th scope="col">Update</th>
                </tr>
              </thead>
              <tbody>
                {rollout.devices.map((d) => (
                  <tr key={d.device}>
                    <td>{roomName(d.device)}</td>
                    <td className="wide device-id">{d.device}</td>
                    <td className={`lvl-${SYMBOL[d.outcome]}`}>
                      <span className="state">
                        <StateSymbol level={SYMBOL[d.outcome]} />
                        {outcomeText(d.outcome)}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {running && (
              <>
                <p className="meta">
                  A sensor that is switched on takes the update within a few minutes.
                  {rollout.budget === 0
                    ? " One failure stops the rollout."
                    : ` More than ${rollout.budget} failed stops the rollout.`}
                </p>
                <div className="actions">
                  {next && (
                    <button
                      type="button"
                      className="btn"
                      disabled={busy}
                      onClick={() => void act(() => client.advanceRollout())}
                    >
                      Go to {next}%
                    </button>
                  )}
                  <button
                    type="button"
                    className="btn"
                    disabled={busy}
                    onClick={() => void act(() => client.haltRollout())}
                  >
                    Stop rollout
                  </button>
                </div>
              </>
            )}
          </>
        ) : (
          <>
            <h2 id="rollout-title">Rollout</h2>
            <p>No update has been rolled out yet.</p>
          </>
        )}
      </section>

      {!running && newest && (
        <section aria-labelledby="start-title">
          <h2 id="start-title">Start a rollout</h2>
          {/* The key makes a fresh upload the chosen version. */}
          <form key={newest.version} className="actions" onSubmit={start}>
            <div className="field">
              <label htmlFor="version">Version</label>
              <select id="version" name="version" defaultValue={newest.version}>
                {releases.map((r) => (
                  <option key={r.version} value={r.version}>
                    {r.version} ({formatSize(r.size)}, {age(r.uploaded_at, now)})
                  </option>
                ))}
              </select>
            </div>
            <div className="field">
              <label htmlFor="budget">Failures allowed</label>
              <input
                id="budget"
                name="budget"
                type="number"
                min="0"
                max="1000"
                defaultValue="0"
                required
              />
            </div>
            <button type="submit" className="btn" disabled={busy}>
              Start with {STAGES[0]}%
            </button>
          </form>
        </section>
      )}

      <section aria-labelledby="upload-title">
        <h2 id="upload-title">Upload a version</h2>
        <form className="actions" onSubmit={upload}>
          <div className="field">
            <label htmlFor="image">Signed image (ventvigil.bin)</label>
            <input ref={image} id="image" type="file" accept=".bin" required />
          </div>
          <button type="submit" className="btn" disabled={busy}>
            Upload
          </button>
        </form>
        <p className="meta" role="status">
          {uploaded && `Version ${uploaded} is uploaded.`}
        </p>
      </section>
    </div>
  );
}
