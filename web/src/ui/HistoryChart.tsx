import { BANDS, hourTicks, linePath, segments, ticks, yRange } from "../domain/chart";
import { formatNumber, formatValue, metricName } from "../domain/format";
import type { Metric, Reading } from "../domain/types";

interface Props {
  readings: Reading[];
  metric: Metric;
  from: number;
  to: number;
  /** Readings further apart than this are drawn with a gap. */
  maxGapMs: number;
  compact?: boolean;
}

const W = 340;
const PAD = { top: 10, right: 46, bottom: 22, left: 40 };

/** A hand-drawn SVG line chart with the rating thresholds as dashed lines. */
export function HistoryChart({ readings, metric, from, to, maxGapMs, compact = false }: Props) {
  const H = compact ? 64 : 180;
  const pad = compact ? { top: 4, right: 4, bottom: 4, left: 4 } : PAD;
  const inRange = readings.filter((r) => {
    const t = Date.parse(r.measured_at);
    return t >= from && t <= to;
  });
  const segs = segments(inRange, metric, maxGapMs);
  const all = segs.flat();
  const [lo, hi] = yRange(all, metric);
  const x = (t: number) => pad.left + ((t - from) / (to - from)) * (W - pad.left - pad.right);
  const y = (v: number) => pad.top + (1 - (v - lo) / (hi - lo)) * (H - pad.top - pad.bottom);
  const values = all.map((p) => p.v);
  const summary =
    values.length === 0
      ? `No ${metricName(metric)} readings in this period.`
      : `${metricName(metric)} over the last ${Math.round((to - from) / 3_600_000)} hours: ` +
        `low ${formatValue(metric, Math.min(...values))}, high ${formatValue(metric, Math.max(...values))}, ` +
        `latest ${formatValue(metric, values.at(-1) ?? 0)}.`;

  return (
    <svg className="chart" viewBox={`0 0 ${W} ${H}`} role="img" aria-label={summary}>
      {!compact &&
        ticks(lo, hi, 4).map((v) => (
          <g key={v}>
            <line
              className="axis"
              x1={pad.left}
              x2={W - pad.right}
              y1={y(v)}
              y2={y(v)}
              strokeOpacity="0.35"
            />
            <text x={pad.left - 6} y={y(v) + 3} textAnchor="end">
              {formatNumber(metric, v)}
            </text>
          </g>
        ))}
      {!compact &&
        hourTicks(from, to, 6).map((t) => (
          <text key={t} x={x(t)} y={H - 6} textAnchor="middle">
            {new Date(t).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })}
          </text>
        ))}
      {BANDS[metric]
        .filter((b) => b.value >= lo && b.value <= hi)
        .map((b) => (
          <g key={b.value} className={`lvl-${b.level}`}>
            <line
              className="band"
              x1={pad.left}
              x2={W - pad.right}
              y1={y(b.value)}
              y2={y(b.value)}
              stroke="currentColor"
            />
            {!compact && (
              <text x={W - pad.right + 4} y={y(b.value) + 3} fill="currentColor">
                {formatNumber(metric, b.value)}
              </text>
            )}
          </g>
        ))}
      {segs.map((s, i) =>
        s.length === 1 ? (
          <circle key={i} cx={x(s[0]?.t ?? 0)} cy={y(s[0]?.v ?? 0)} r="1.75" fill="var(--ink)" />
        ) : (
          <path key={i} className="series" d={linePath(s, x, y)} />
        ),
      )}
    </svg>
  );
}
