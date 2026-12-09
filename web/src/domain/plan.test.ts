import { doorPath, nextRoom, parsePlan, walls, type PlanRoom } from "./plan";

const grid: PlanRoom[] = [
  { room: "a", x: 0, y: 0, w: 100, h: 100 },
  { room: "b", x: 100, y: 0, w: 100, h: 100 },
  { room: "c", x: 0, y: 100, w: 100, h: 100 },
  { room: "d", x: 100, y: 100, w: 200, h: 100 },
];

describe("parsePlan", () => {
  const ok = {
    title: "Ground floor",
    width: 300,
    height: 200,
    rooms: [
      {
        room: "a",
        x: 0,
        y: 0,
        w: 100,
        h: 100,
        door: { wall: "s", at: 10, width: 30 },
        sensor: { x: 90, y: 10 },
      },
    ],
  };

  it("accepts a valid plan", () => {
    expect(parsePlan(ok).rooms[0]?.door).toEqual({ wall: "s", at: 10, width: 30 });
  });

  it.each([
    ["not an object", null],
    ["no rooms", { title: "t", width: 1, height: 1 }],
    ["bad room", { ...ok, rooms: [{ room: "a", x: -1, y: 0, w: 1, h: 1 }] }],
    ["outside", { ...ok, rooms: [{ room: "a", x: 250, y: 0, w: 100, h: 10 }] }],
    [
      "bad door wall",
      {
        ...ok,
        rooms: [{ room: "a", x: 0, y: 0, w: 100, h: 100, door: { wall: "up", at: 0, width: 10 } }],
      },
    ],
    [
      "door too wide",
      {
        ...ok,
        rooms: [{ room: "a", x: 0, y: 0, w: 100, h: 100, door: { wall: "e", at: 90, width: 20 } }],
      },
    ],
    [
      "bad sensor",
      { ...ok, rooms: [{ room: "a", x: 0, y: 0, w: 100, h: 100, sensor: { x: "1" } }] },
    ],
  ])("rejects %s", (_, plan) => {
    expect(() => parsePlan(plan)).toThrow();
  });
});

describe("nextRoom", () => {
  it("moves to the neighbour in each direction", () => {
    expect(nextRoom(grid, "a", "right")).toBe("b");
    expect(nextRoom(grid, "a", "down")).toBe("c");
    expect(nextRoom(grid, "d", "left")).toBe("c");
    expect(nextRoom(grid, "d", "up")).toBe("b");
  });

  it("stays put at an edge and recovers from an unknown room", () => {
    expect(nextRoom(grid, "a", "up")).toBe("a");
    expect(nextRoom(grid, "zz", "left")).toBe("a");
    expect(nextRoom([], "zz", "left")).toBe("zz");
  });
});

describe("walls and doors", () => {
  const room: PlanRoom = { room: "a", x: 10, y: 20, w: 100, h: 50 };

  it("draws four walls without a door", () => {
    expect(walls(room)).toHaveLength(4);
    expect(doorPath(room)).toBeNull();
  });

  it.each(["n", "s", "e", "w"] as const)("leaves a gap for a door on wall %s", (wall) => {
    const r = { ...room, door: { wall, at: 10, width: 20 } };
    const segs = walls(r);
    expect(segs).toHaveLength(5);
    const length = segs.reduce((sum, s) => sum + Math.hypot(s.x2 - s.x1, s.y2 - s.y1), 0);
    expect(length).toBe(2 * (100 + 50) - 20);
    expect(doorPath(r)).toMatch(/^M[\d. ]+L[\d. ]+A20 20 0 0 [01] [\d. ]+$/);
  });

  it("drops a zero-length stub when the door starts at a corner", () => {
    expect(walls({ ...room, door: { wall: "n", at: 0, width: 20 } })).toHaveLength(4);
  });
});
