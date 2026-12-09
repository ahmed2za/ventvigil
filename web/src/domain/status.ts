import { formatValue } from "./format";
import type { Alert, Device, Level, Metric } from "./types";

export type RoomLevel = Level | "offline" | "empty";

export interface RoomStatus {
  level: RoomLevel;
  /** The metric driving the level, when one does. */
  worst: { metric: Metric; label: string; value: number } | null;
  devices: Device[];
  alerts: Alert[];
}

const RANK: Record<Level, number> = { good: 0, fair: 1, poor: 2, bad: 3 };
const ORDER: readonly Metric[] = ["co2", "pm25", "temperature", "humidity"];

export function roomStatus(roomId: string, devices: Device[], alerts: Alert[]): RoomStatus {
  const inRoom = devices.filter((d) => d.room === roomId);
  const ids = new Set(inRoom.map((d) => d.id));
  const roomAlerts = alerts.filter((a) => ids.has(a.device));
  const reporting = inRoom.filter((d) => d.latest !== null);
  if (reporting.length === 0)
    return { level: "empty", worst: null, devices: inRoom, alerts: roomAlerts };
  const online = reporting.filter((d) => !d.offline);
  if (online.length === 0)
    return { level: "offline", worst: null, devices: inRoom, alerts: roomAlerts };

  let level: Level = "good";
  let worst: RoomStatus["worst"] = null;
  for (const d of online) {
    for (const m of ORDER) {
      const v = d.latest?.values[m];
      if (v && RANK[v.level] > RANK[level]) {
        level = v.level;
        worst = { metric: m, label: v.label, value: v.value };
      }
    }
  }
  return { level, worst, devices: inRoom, alerts: roomAlerts };
}

/** What the occupant should do, in one sentence. */
export function alertMessage(a: Alert, roomName: string): string {
  switch (a.metric) {
    case "co2":
      return `CO₂ ${formatValue("co2", a.value)} in ${roomName}: open a window.`;
    case "pm25":
      return `PM2.5 ${formatValue("pm25", a.value)} in ${roomName}: ventilate and look for smoke or cooking.`;
    case "offline":
      return `The sensor in ${roomName} stopped reporting: check its power and Wi-Fi.`;
  }
}

/** A text label for each level, so state never depends on colour alone. */
export function levelText(level: RoomLevel): string {
  return {
    good: "Good",
    fair: "Fair",
    poor: "Poor",
    bad: "Bad",
    offline: "No signal",
    empty: "No sensor",
  }[level];
}
