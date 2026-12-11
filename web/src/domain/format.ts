import type { AlertMetric, Metric } from "./types";

const UNITS: Record<Metric, string> = {
  co2: "ppm",
  pm25: "µg/m³",
  temperature: "°C",
  humidity: "%",
};

const NAMES: Record<Metric, string> = {
  co2: "CO₂",
  pm25: "PM2.5",
  temperature: "Temperature",
  humidity: "Humidity",
};

const DIGITS: Record<Metric, number> = { co2: 0, pm25: 1, temperature: 1, humidity: 0 };

export const metricName = (m: Metric): string => NAMES[m];
export const unit = (m: Metric): string => UNITS[m];

export function formatNumber(m: Metric, v: number): string {
  return new Intl.NumberFormat("en", {
    minimumFractionDigits: DIGITS[m],
    maximumFractionDigits: DIGITS[m],
  }).format(v);
}

export function formatValue(m: Metric, v: number): string {
  return `${formatNumber(m, v)} ${UNITS[m]}`;
}

export function alertMetricName(m: AlertMetric): string {
  return m === "offline" ? "Sensor offline" : NAMES[m];
}

/** "just now", "40 s ago", "5 min ago", "3 h ago", "2 d ago". */
export function age(iso: string, now: number): string {
  const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000));
  if (s < 5) return "just now";
  if (s < 60) return `${s} s ago`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} min ago`;
  const h = Math.floor(m / 60);
  if (h < 48) return `${h} h ago`;
  return `${Math.floor(h / 24)} d ago`;
}

export const formatSize = (bytes: number): string => `${Math.round(bytes / 1024)} KB`;
