import type { RoomLevel } from "../domain/status";

/**
 * A shape per level, so state reads without colour: tick, hollow triangle,
 * filled triangle, filled square, dashed circle, empty circle.
 */
export function StateSymbol({ level, size = 14 }: { level: RoomLevel; size?: number }) {
  const shape = {
    good: <path d="M2 7.5l3.5 3.5L12 3.5" fill="none" stroke="currentColor" strokeWidth="2" />,
    fair: <path d="M7 2l5.5 10h-11z" fill="none" stroke="currentColor" strokeWidth="1.75" />,
    poor: <path d="M7 1.5l6 11H1z" fill="currentColor" />,
    bad: <rect x="2" y="2" width="10" height="10" fill="currentColor" />,
    offline: (
      <circle
        cx="7"
        cy="7"
        r="5"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.75"
        strokeDasharray="2.5 2"
      />
    ),
    empty: <circle cx="7" cy="7" r="5" fill="none" stroke="currentColor" strokeWidth="1.25" />,
  }[level];
  return (
    <svg width={size} height={size} viewBox="0 0 14 14" aria-hidden="true" focusable="false">
      {shape}
    </svg>
  );
}
