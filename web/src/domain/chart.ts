import type { Level, Metric, Reading } from "./types";

export interface Point {
  t: number;
  v: number;
}

export interface Band {
  value: number;
  level: Level;
  label: string;
}

/** Lines drawn on history charts where the rating changes (mirrors domain.Rate in the backend). */
export const BANDS: Record<Metric, Band[]> = {
  co2: [
    { value: 800, level: "fair", label: "fair" },
    { value: 1000, level: "poor", label: "poor" },
    { value: 1400, level: "bad", label: "bad" },
  ],
  pm25: [
    { value: 9, level: "fair", label: "moderate" },
    { value: 35.4, level: "poor", label: "unhealthy, sensitive" },
    { value: 55.4, level: "bad", label: "unhealthy" },
  ],
  temperature: [
    { value: 20, level: "fair", label: "too cold below" },
    { value: 26, level: "fair", label: "too warm above" },
  ],
  humidity: [
    { value: 30, level: "fair", label: "too dry below" },
    { value: 60, level: "fair", label: "too humid above" },
  ],
};

/**
 * Turns readings into line segments, breaking the line where readings are
 * further apart than maxGapMs so an outage shows as a gap, not a straight line.
 */
export function segments(readings: Reading[], metric: Metric, maxGapMs: number): Point[][] {
  const pts = readings
    .map((r) => ({ t: Date.parse(r.measured_at), v: r.values[metric].value }))
    .sort((a, b) => a.t - b.t);
  const out: Point[][] = [];
  let cur: Point[] = [];
  for (const p of pts) {
    const last = cur.at(-1);
    if (last && p.t - last.t > maxGapMs) {
      out.push(cur);
      cur = [];
    }
    cur.push(p);
  }
  if (cur.length) out.push(cur);
  return out;
}

/**
 * The y range to draw: the data, plus any band lines close enough to the data
 * to give it context, padded by 10%.
 */
export function yRange(points: Point[], metric: Metric): [number, number] {
  if (points.length === 0) {
    const b = BANDS[metric];
    return [0, (b.at(-1)?.value ?? 100) * 1.1];
  }
  let lo = Math.min(...points.map((p) => p.v));
  let hi = Math.max(...points.map((p) => p.v));
  for (const b of BANDS[metric]) {
    if (b.value <= hi * 1.5 && b.value >= lo * 0.67) {
      lo = Math.min(lo, b.value);
      hi = Math.max(hi, b.value);
    }
  }
  const pad = (hi - lo || Math.abs(hi) || 1) * 0.1;
  return [Math.max(0, lo - pad), hi + pad];
}

/** Round tick values: 1, 2 or 5 times a power of ten, about `count` of them. */
export function ticks(lo: number, hi: number, count: number): number[] {
  const raw = (hi - lo) / Math.max(1, count);
  const pow = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 5, 10].map((m) => m * pow).find((s) => s >= raw) ?? raw;
  const out: number[] = [];
  for (let v = Math.ceil(lo / step) * step; v <= hi + 1e-9; v += step)
    out.push(Number(v.toFixed(10)));
  return out;
}

/** Whole-hour times every `everyH` hours inside [from, to]. */
export function hourTicks(from: number, to: number, everyH: number): number[] {
  const hour = 3_600_000;
  const step = everyH * hour;
  const out: number[] = [];
  for (let t = Math.ceil(from / step) * step; t <= to; t += step) out.push(t);
  return out;
}

/** An SVG path for one segment, given scale functions. */
export function linePath(pts: Point[], x: (t: number) => number, y: (v: number) => number): string {
  return pts.map((p, i) => `${i ? "L" : "M"}${x(p.t).toFixed(1)} ${y(p.v).toFixed(1)}`).join("");
}
