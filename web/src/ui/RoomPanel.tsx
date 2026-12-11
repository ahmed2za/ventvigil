import { useEffect, useRef, useState } from "react";
import type { Client } from "../api/client";
import { age, formatNumber, metricName, unit } from "../domain/format";
import { levelText, type RoomStatus } from "../domain/status";
import { METRICS, type Metric, type Reading, type Room } from "../domain/types";
import { HistoryChart } from "./HistoryChart";
import { RevokeDevice } from "./RevokeDevice";
import { StateSymbol } from "./Symbol";

const DAY = 24 * 3_600_000;
const TREND = 3 * 3_600_000;

interface Props {
  room: Room;
  status: RoomStatus;
  client: Client;
  onRevoked: () => void;
  now: number;
  /** Gap after which a chart line breaks: three missed publish intervals. */
  maxGapMs: number;
}

type History =
  | { device: string; status: "ready"; readings: Reading[] }
  | { device: string; status: "error"; error: string };

/** The instrument card for one room: current values, trend and 24-hour history. */
export function RoomPanel({ room, status, client, onRevoked, now, maxGapMs }: Props) {
  const device = status.devices.find((d) => d.latest) ?? status.devices[0];
  const latest = device?.latest ?? null;
  const [fetched, setFetched] = useState<History | null>(null);
  const [live, setLive] = useState<Reading[]>([]);
  const [metric, setMetric] = useState<Metric>("co2");
  const deviceId = device?.id;
  const top = useRef<HTMLElement>(null);

  // On one-column layouts the panel opens below the fold.
  useEffect(() => {
    if (window.matchMedia("(max-width: 960px)").matches) top.current?.scrollIntoView();
  }, []);

  useEffect(() => {
    if (!deviceId) return;
    let current = true;
    const to = new Date();
    client
      .history(deviceId, new Date(to.getTime() - DAY), to)
      .then((readings) => {
        if (current) setFetched({ device: deviceId, status: "ready", readings });
      })
      .catch((e: unknown) => {
        const error = e instanceof Error ? e.message : "Failed to load";
        if (current) setFetched({ device: deviceId, status: "error", error });
      });
    return () => {
      current = false;
    };
  }, [client, deviceId]);

  // Collect live readings as they arrive (React's "adjust state while
  // rendering" pattern), so the chart moves without refetching.
  if (latest && live.at(-1) !== latest) setLive([...live, latest]);

  // Loading is derived: no result has arrived for this device yet.
  const history = fetched?.device === deviceId ? fetched : null;
  const base = history?.status === "ready" ? history.readings : [];
  const known = new Set(base.map((r) => r.seq));
  const readings = [...base, ...live.filter((r) => r.device === deviceId && !known.has(r.seq))];

  return (
    <>
      <section ref={top} aria-labelledby="room-title">
        <div className="card-head">
          <h2 id="room-title">{room.name}</h2>
          <span className={`state lvl-${status.level}`}>
            <StateSymbol level={status.level} />
            {levelText(status.level)}
          </span>
        </div>

        {latest ? (
          <>
            <p className="reading">
              <span className="big num">{formatNumber("co2", latest.values.co2.value)}</span>
              <span className="unit">ppm CO₂</span>
              <span className={`state lvl-${latest.values.co2.level}`}>
                {latest.values.co2.label}
              </span>
            </p>
            {history?.status === "ready" && (
              <HistoryChart
                readings={readings}
                metric="co2"
                from={now - TREND}
                to={now}
                maxGapMs={maxGapMs}
                compact
              />
            )}
            <dl className="metrics">
              {METRICS.filter((m) => m !== "co2").map((m) => (
                <div key={m}>
                  <dt>{metricName(m)}</dt>
                  <dd className="num">
                    {formatNumber(m, latest.values[m].value)}{" "}
                    <span className="muted">{unit(m)}</span>
                    <small className={`lvl-${latest.values[m].level}`}>
                      {latest.values[m].label}
                    </small>
                  </dd>
                </div>
              ))}
            </dl>
            <p className="meta">
              Updated {age(latest.measured_at, now)}
              {latest.warming_up && " · sensor warming up"}
              {device &&
                ` · ${device.id} · firmware ${device.health.fw_version} · Wi-Fi ${device.health.rssi} dBm`}
            </p>
          </>
        ) : (
          <p className="meta">
            {device
              ? "This sensor has not reported yet."
              : "No sensor in this room yet. Add one from the Android app."}
          </p>
        )}
      </section>

      {device && (
        <section aria-labelledby="history-title">
          <h2 id="history-title">Last 24 hours</h2>
          <div className="chart-tabs" role="group" aria-label="Metric">
            {METRICS.map((m) => (
              <button
                key={m}
                type="button"
                className="btn"
                aria-pressed={m === metric}
                onClick={() => {
                  setMetric(m);
                }}
              >
                {metricName(m)}
              </button>
            ))}
          </div>
          {!history && (
            <p className="meta" aria-busy="true">
              Loading history...
            </p>
          )}
          {history?.status === "error" && (
            <p className="error" role="alert">
              {history.error}
            </p>
          )}
          {history?.status === "ready" && (
            <HistoryChart
              readings={readings}
              metric={metric}
              from={now - DAY}
              to={now}
              maxGapMs={maxGapMs}
            />
          )}
        </section>
      )}

      {device && (
        <section aria-label="Sensor">
          <RevokeDevice key={device.id} device={device.id} client={client} onRevoked={onRevoked} />
        </section>
      )}
    </>
  );
}
