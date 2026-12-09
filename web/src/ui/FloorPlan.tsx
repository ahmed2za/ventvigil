import { useRef, useState, type KeyboardEvent } from "react";
import { formatValue, metricName } from "../domain/format";
import {
  doorPath,
  nextRoom,
  walls,
  type Direction,
  type Plan,
  type PlanRoom,
} from "../domain/plan";
import { levelText, type RoomStatus } from "../domain/status";
import type { Room } from "../domain/types";
import { StateSymbol } from "./Symbol";

interface Props {
  plan: Plan;
  rooms: Room[];
  statuses: Map<string, RoomStatus>;
  selected: string | null;
  onSelect: (room: string) => void;
}

const KEYS: Record<string, Direction> = {
  ArrowUp: "up",
  ArrowDown: "down",
  ArrowLeft: "left",
  ArrowRight: "right",
};

const HATCHED = new Set(["fair", "poor", "bad"]);

export function FloorPlan({ plan, rooms, statuses, selected, onSelect }: Props) {
  const names = new Map(rooms.map((r) => [r.id, r.name]));
  const placed = plan.rooms.filter((p) => names.has(p.room));
  const refs = useRef(new Map<string, SVGGElement>());
  const [focusId, setFocusId] = useState<string | null>(null);
  // Roving tabindex: one room is in the tab order; arrows move between rooms.
  const tabbable = placed.some((p) => p.room === focusId) ? focusId : (selected ?? placed[0]?.room);

  function onKey(e: KeyboardEvent, id: string) {
    const dir = KEYS[e.key];
    if (dir) {
      e.preventDefault();
      const next = nextRoom(placed, id, dir);
      setFocusId(next);
      refs.current.get(next)?.focus();
    } else if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      onSelect(id);
    }
  }

  return (
    <svg viewBox={`0 0 ${plan.width} ${plan.height}`} aria-labelledby="plan-title">
      <title id="plan-title">{`${plan.title}: air quality by room. Use the arrow keys to move between rooms.`}</title>
      <defs>
        <pattern
          id="hatch-fair"
          className="hatch-fair"
          width="18"
          height="18"
          patternUnits="userSpaceOnUse"
          patternTransform="rotate(45)"
        >
          <line x1="0" y1="0" x2="0" y2="18" />
        </pattern>
        <pattern
          id="hatch-poor"
          className="hatch-poor"
          width="8"
          height="8"
          patternUnits="userSpaceOnUse"
          patternTransform="rotate(45)"
        >
          <line x1="0" y1="0" x2="0" y2="8" />
        </pattern>
        <pattern
          id="hatch-bad"
          className="hatch-bad"
          width="8"
          height="8"
          patternUnits="userSpaceOnUse"
        >
          <path d="M0 0L8 8M8 0L0 8" />
        </pattern>
      </defs>

      {plan.rooms
        .filter((p) => !names.has(p.room))
        .map((p) => (
          <text
            key={p.room}
            x={p.x + p.w / 2}
            y={p.y + p.h / 2 + 5}
            textAnchor="middle"
            className="room-name muted"
            aria-hidden="true"
          >
            {p.room === "hall" ? "Hall" : p.room}
          </text>
        ))}

      {placed.map((p) => {
        const status = statuses.get(p.room);
        const level = status?.level ?? "empty";
        const name = names.get(p.room) ?? p.room;
        const value = headline(status);
        const label = [name, levelText(level), value, alertCount(status)]
          .filter(Boolean)
          .join(", ");
        return (
          <g
            key={p.room}
            ref={(el) => {
              if (el) refs.current.set(p.room, el);
              else refs.current.delete(p.room);
            }}
            className={`room lvl-${level}`}
            role="button"
            tabIndex={p.room === tabbable ? 0 : -1}
            aria-pressed={p.room === selected}
            aria-label={label}
            onClick={() => {
              onSelect(p.room);
            }}
            onKeyDown={(e) => {
              onKey(e, p.room);
            }}
            onFocus={() => {
              setFocusId(p.room);
            }}
          >
            <rect className="hit" x={p.x} y={p.y} width={p.w} height={p.h} />
            {HATCHED.has(level) && (
              <rect x={p.x} y={p.y} width={p.w} height={p.h} fill={`url(#hatch-${level})`} />
            )}
            {level === "offline" && (
              <rect
                className="offline"
                x={p.x + 10}
                y={p.y + 10}
                width={p.w - 20}
                height={p.h - 20}
              />
            )}
            <rect className="ring" x={p.x + 6} y={p.y + 6} width={p.w - 12} height={p.h - 12} />
            <RoomLabel room={p} name={name} level={level} value={value && shortLabel(value)} />
            {p.sensor && <SensorMark x={p.sensor.x} y={p.sensor.y} />}
          </g>
        );
      })}

      <g aria-hidden="true" pointerEvents="none">
        {plan.rooms.flatMap((p) =>
          walls(p).map((s, i) => <line key={`${p.room}-${i}`} className="wall" {...s} />),
        )}
        {plan.rooms.map((p) => {
          const d = doorPath(p);
          return d && <path key={p.room} className="door" d={d} />;
        })}
      </g>
    </svg>
  );
}

function RoomLabel({
  room: p,
  name,
  level,
  value,
}: {
  room: PlanRoom;
  name: string;
  level: RoomStatus["level"];
  value: string | null;
}) {
  // An annotation tag behind the text keeps it legible over any hatching.
  // Width is estimated from character counts (mono value ≈ 13.3 px a glyph).
  const tagW = Math.min(
    p.w - 24,
    Math.max(name.length * 10.5, (value?.length ?? 0) * 13.3, 110) + 22,
  );
  return (
    <g aria-hidden="true">
      <rect className="tag" x={p.x + 12} y={p.y + 16} width={tagW} height={value ? 92 : 62} />
      <text x={p.x + 22} y={p.y + 38} className="room-name">
        {name}
      </text>
      {value && (
        <text x={p.x + 22} y={p.y + 72} className="room-value">
          {value}
        </text>
      )}
      <g transform={`translate(${p.x + 22} ${p.y + (value ? 86 : 52)})`} className="room-state">
        <StateSymbol level={level} size={16} />
        <text x="24" y="13" fill="currentColor">
          {levelText(level)}
        </text>
      </g>
    </g>
  );
}

/** The plan symbol for a wall-mounted sensor: a circle with a cross. */
function SensorMark({ x, y }: { x: number; y: number }) {
  return (
    <g aria-hidden="true" className="sensor" transform={`translate(${x} ${y})`}>
      <circle r="9" fill="var(--paper-raised)" stroke="var(--ink)" strokeWidth="1.5" />
      <path d="M-6 0H6M0 -6V6" stroke="var(--ink)" strokeWidth="1.25" />
    </g>
  );
}

/** The value that explains the room's state: its worst metric, else CO2. */
function headline(s: RoomStatus | undefined): string | null {
  if (s?.worst)
    return `${metricName(s.worst.metric)} ${formatValue(s.worst.metric, s.worst.value)}`;
  const latest = s?.devices.find((d) => d.latest && !d.offline)?.latest;
  return latest ? `${metricName("co2")} ${formatValue("co2", latest.values.co2.value)}` : null;
}

// The plan has little room per label; the accessible name keeps the full words.
function shortLabel(value: string): string {
  return value.replace(/^Temperature /, "Temp ").replace(/^Humidity /, "RH ");
}

function alertCount(s: RoomStatus | undefined): string {
  const n = s?.alerts.length ?? 0;
  return n === 0 ? "" : `${n} open alert${n > 1 ? "s" : ""}`;
}
