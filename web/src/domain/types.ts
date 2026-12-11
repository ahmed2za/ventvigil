// Mirrors the backend's JSON (backend/internal/adapter/httpapi/dto.go).

export type Metric = "co2" | "pm25" | "temperature" | "humidity";
export type AlertMetric = "co2" | "pm25" | "offline";
export type Level = "good" | "fair" | "poor" | "bad";

export const METRICS: readonly Metric[] = ["co2", "pm25", "temperature", "humidity"];

export interface Value {
  value: number;
  level: Level;
  label: string;
}

export interface Reading {
  device: string;
  seq: number;
  measured_at: string;
  warming_up: boolean;
  values: Record<Metric, Value>;
}

export interface Alert {
  id: number;
  device: string;
  metric: AlertMetric;
  value: number;
  opened_at: string;
  cleared_at: string | null;
}

export interface Room {
  id: string;
  name: string;
}

export interface Health {
  fw_version: string;
  uptime_s: number;
  free_heap_bytes: number;
  rssi: number;
  reset_reason: string;
  buffered: number;
}

export interface Device {
  id: string;
  room: string;
  state: "active" | "revoked";
  offline: boolean;
  last_seen: string | null;
  health: Health;
  latest: Reading | null;
}

export interface Overview {
  rooms: Room[];
  devices: Device[];
  alerts: Alert[];
}

export type LiveEvent =
  { type: "reading"; reading: Reading } | { type: "alert.opened" | "alert.cleared"; alert: Alert };

export interface Release {
  version: string;
  sha256: string;
  size: number;
  uploaded_at: string;
}

export type Outcome = "pending" | "updated" | "failed";

export interface Rollout {
  version: string;
  percent: number;
  /** How many failures it survives. */
  budget: number;
  state: "running" | "halted" | "completed";
  started_at: string;
  devices: { device: string; outcome: Outcome }[];
}
