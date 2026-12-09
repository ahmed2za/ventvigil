// The floor plan: rooms drawn as rectangles, loaded from /plan.json so a
// deployment can describe its own building without a code change.

export type Wall = "n" | "s" | "e" | "w";

export interface Door {
  wall: Wall;
  /** Distance of the hinge from the wall's start (its top or left end). */
  at: number;
  width: number;
}

export interface PlanRoom {
  room: string;
  x: number;
  y: number;
  w: number;
  h: number;
  door?: Door;
  sensor?: { x: number; y: number };
}

export interface Plan {
  title: string;
  width: number;
  height: number;
  rooms: PlanRoom[];
}

const isObj = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null;
const isNum = (v: unknown): v is number => typeof v === "number" && Number.isFinite(v) && v >= 0;

/** Validates untrusted JSON into a Plan, or throws with the first problem found. */
export function parsePlan(json: unknown): Plan {
  if (!isObj(json) || typeof json.title !== "string" || !isNum(json.width) || !isNum(json.height)) {
    throw new Error("plan needs title, width and height");
  }
  if (!Array.isArray(json.rooms)) throw new Error("plan needs a rooms array");
  const { width, height } = json;
  const rooms = json.rooms.map((r: unknown, i): PlanRoom => {
    if (!isObj(r) || typeof r.room !== "string" || ![r.x, r.y, r.w, r.h].every(isNum)) {
      throw new Error(`room ${i}: needs room, x, y, w, h`);
    }
    const room: PlanRoom = {
      room: r.room,
      x: r.x as number,
      y: r.y as number,
      w: r.w as number,
      h: r.h as number,
    };
    if (room.x + room.w > width || room.y + room.h > height)
      throw new Error(`room ${r.room} is outside the plan`);
    if (r.door !== undefined) {
      const d = r.door;
      if (
        !isObj(d) ||
        !["n", "s", "e", "w"].includes(d.wall as string) ||
        !isNum(d.at) ||
        !isNum(d.width)
      ) {
        throw new Error(`room ${r.room}: bad door`);
      }
      const length = d.wall === "n" || d.wall === "s" ? room.w : room.h;
      if (d.at + d.width > length) throw new Error(`room ${r.room}: door does not fit its wall`);
      room.door = { wall: d.wall as Wall, at: d.at, width: d.width };
    }
    if (r.sensor !== undefined) {
      if (!isObj(r.sensor) || !isNum(r.sensor.x) || !isNum(r.sensor.y))
        throw new Error(`room ${r.room}: bad sensor`);
      room.sensor = { x: r.sensor.x, y: r.sensor.y };
    }
    return room;
  });
  return { title: json.title, width, height, rooms };
}

export type Direction = "up" | "down" | "left" | "right";

const VEC: Record<Direction, [number, number]> = {
  up: [0, -1],
  down: [0, 1],
  left: [-1, 0],
  right: [1, 0],
};

/**
 * The room to move focus to from `current` with an arrow key: the nearest
 * centre that lies in that direction, with off-axis distance weighted so
 * "right" prefers the room beside you over one diagonally below.
 */
export function nextRoom(rooms: PlanRoom[], current: string, dir: Direction): string {
  const from = rooms.find((r) => r.room === current);
  if (!from) return rooms[0]?.room ?? current;
  const [dx, dy] = VEC[dir];
  const cx = from.x + from.w / 2;
  const cy = from.y + from.h / 2;
  let best = current;
  let bestScore = Infinity;
  for (const r of rooms) {
    if (r.room === current) continue;
    const vx = r.x + r.w / 2 - cx;
    const vy = r.y + r.h / 2 - cy;
    const along = vx * dx + vy * dy;
    if (along <= 0) continue;
    const across = Math.abs(vx * dy - vy * dx);
    const score = along + 2 * across;
    if (score < bestScore) {
      bestScore = score;
      best = r.room;
    }
  }
  return best;
}

export interface Segment {
  x1: number;
  y1: number;
  x2: number;
  y2: number;
}

/** The four walls of a room as segments, leaving a gap where the door is. */
export function walls(r: PlanRoom): Segment[] {
  const { x, y, w, h, door } = r;
  const sides: Record<Wall, Segment> = {
    n: { x1: x, y1: y, x2: x + w, y2: y },
    s: { x1: x, y1: y + h, x2: x + w, y2: y + h },
    w: { x1: x, y1: y, x2: x, y2: y + h },
    e: { x1: x + w, y1: y, x2: x + w, y2: y + h },
  };
  const out: Segment[] = [];
  for (const wall of ["n", "e", "s", "w"] as const) {
    const s = sides[wall];
    if (door?.wall !== wall) {
      out.push(s);
      continue;
    }
    const horizontal = wall === "n" || wall === "s";
    const a = door.at;
    const b = door.at + door.width;
    if (horizontal) {
      out.push({ ...s, x2: x + a }, { ...s, x1: x + b });
    } else {
      out.push({ ...s, y2: y + a }, { ...s, y1: y + b });
    }
  }
  return out.filter((s) => s.x1 !== s.x2 || s.y1 !== s.y2);
}

/** The door leaf and its quarter-circle swing into the room, as one SVG path. */
export function doorPath(r: PlanRoom): string | null {
  const d = r.door;
  if (!d) return null;
  const { x, y, w, h } = r;
  const s = d.width;
  switch (d.wall) {
    case "n": {
      const hx = x + d.at;
      return `M${hx} ${y}L${hx} ${y + s}A${s} ${s} 0 0 0 ${hx + s} ${y}`;
    }
    case "s": {
      const hx = x + d.at;
      return `M${hx} ${y + h}L${hx} ${y + h - s}A${s} ${s} 0 0 1 ${hx + s} ${y + h}`;
    }
    case "w": {
      const hy = y + d.at;
      return `M${x} ${hy}L${x + s} ${hy}A${s} ${s} 0 0 1 ${x} ${hy + s}`;
    }
    case "e": {
      const hy = y + d.at;
      return `M${x + w} ${hy}L${x + w - s} ${hy}A${s} ${s} 0 0 0 ${x + w} ${hy + s}`;
    }
  }
}
