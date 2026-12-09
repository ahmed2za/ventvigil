import { reading } from "../testing/fixtures";
import { hourTicks, linePath, segments, ticks, yRange } from "./chart";

const at = (min: number) =>
  new Date(Date.parse("2026-12-08T12:00:00Z") + min * 60_000).toISOString();

describe("segments", () => {
  it("sorts and splits on gaps", () => {
    const rs = [reading("d", 3, at(10)), reading("d", 1, at(0)), reading("d", 2, at(1))];
    const segs = segments(rs, "co2", 5 * 60_000);
    expect(segs.map((s) => s.map((p) => p.v))).toEqual([[1, 2], [3]]);
    expect(segments([], "co2", 1)).toEqual([]);
  });
});

describe("yRange", () => {
  it("includes nearby bands and pads", () => {
    const [lo, hi] = yRange(
      [
        { t: 0, v: 700 },
        { t: 1, v: 950 },
      ],
      "co2",
    );
    expect(lo).toBeLessThan(700);
    expect(hi).toBeGreaterThan(1000); // the 1000 band is close enough to show
    expect(hi).toBeLessThan(1400 * 1.1);
  });

  it("handles flat and empty data", () => {
    const [lo, hi] = yRange([{ t: 0, v: 0 }], "humidity");
    expect(lo).toBe(0);
    expect(hi).toBeGreaterThan(0);
    expect(yRange([], "pm25")[1]).toBeCloseTo(55.4 * 1.1);
  });
});

describe("ticks", () => {
  it("picks round steps", () => {
    expect(ticks(380, 1520, 4)).toEqual([500, 1000, 1500]);
    expect(ticks(0, 1, 4)).toEqual([0, 0.5, 1]);
    expect(ticks(18.2, 24.9, 4)).toEqual([20, 22, 24]);
  });
});

describe("hourTicks and linePath", () => {
  it("places ticks on whole hours", () => {
    const from = Date.parse("2026-12-08T01:30:00Z");
    expect(hourTicks(from, from + 12 * 3_600_000, 6).map((t) => new Date(t).toISOString())).toEqual(
      ["2026-12-08T06:00:00.000Z", "2026-12-08T12:00:00.000Z"],
    );
  });

  it("draws a path", () => {
    expect(
      linePath(
        [
          { t: 0, v: 1 },
          { t: 1, v: 2 },
        ],
        (t) => t * 10,
        (v) => v,
      ),
    ).toBe("M0.0 1.0L10.0 2.0");
  });
});
