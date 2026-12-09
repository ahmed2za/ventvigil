import type { Alert, Device, Level, Reading } from "../domain/types";

export const T0 = "2026-12-08T12:00:00Z";

export function reading(device: string, co2: number, at = T0, level: Level = "good"): Reading {
  return {
    device,
    seq: 1,
    measured_at: at,
    warming_up: false,
    values: {
      co2: { value: co2, level, label: level },
      pm25: { value: 4, level: "good", label: "good" },
      temperature: { value: 21.5, level: "good", label: "comfortable" },
      humidity: { value: 44, level: "good", label: "comfortable" },
    },
  };
}

export function device(
  id: string,
  room: string,
  latest: Reading | null = null,
  offline = false,
): Device {
  return {
    id,
    room,
    state: "active",
    offline,
    last_seen: latest?.measured_at ?? null,
    health: {
      fw_version: "1.0.0",
      uptime_s: 60,
      free_heap_bytes: 150000,
      rssi: -60,
      reset_reason: "poweron",
      buffered: 0,
    },
    latest,
  };
}

export function alert(id: number, dev: string, metric: Alert["metric"], value = 1200): Alert {
  return { id, device: dev, metric, value, opened_at: T0, cleared_at: null };
}
