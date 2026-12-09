import { alert, device, reading } from "../testing/fixtures";
import { alertMessage, levelText, roomStatus } from "./status";

describe("roomStatus", () => {
  it("is empty without a reporting sensor", () => {
    expect(roomStatus("a", [], []).level).toBe("empty");
    expect(roomStatus("a", [device("d", "a")], []).level).toBe("empty");
  });

  it("is offline when every reporting sensor is offline", () => {
    const s = roomStatus(
      "a",
      [device("d", "a", reading("d", 500), true)],
      [alert(1, "d", "offline")],
    );
    expect(s.level).toBe("offline");
    expect(s.alerts).toHaveLength(1);
  });

  it("takes the worst metric of the online sensors", () => {
    const poorCo2 = reading("d1", 1300, undefined, "poor");
    const fairTemp = reading("d2", 500);
    fairTemp.values.temperature = { value: 27, level: "fair", label: "too warm" };
    const s = roomStatus(
      "a",
      [
        device("d1", "a", poorCo2),
        device("d2", "a", fairTemp),
        device("x", "b", reading("x", 5000, undefined, "bad")),
      ],
      [],
    );
    expect(s.level).toBe("poor");
    expect(s.worst).toEqual({ metric: "co2", label: "poor", value: 1300 });
    expect(s.devices).toHaveLength(2);
  });

  it("is good with no problem metric", () => {
    expect(roomStatus("a", [device("d", "a", reading("d", 500))], [])).toMatchObject({
      level: "good",
      worst: null,
    });
  });
});

describe("alertMessage", () => {
  it("tells the occupant what to do", () => {
    expect(alertMessage(alert(1, "d", "co2", 1350), "Bedroom")).toBe(
      "CO₂ 1,350 ppm in Bedroom: open a window.",
    );
    expect(alertMessage(alert(1, "d", "pm25", 42.25), "Kitchen")).toContain(
      "PM2.5 42.3 µg/m³ in Kitchen",
    );
    expect(alertMessage(alert(1, "d", "offline", 0), "Study")).toContain(
      "sensor in Study stopped reporting",
    );
  });
});

describe("levelText", () => {
  it("labels every level", () => {
    expect(
      ["good", "fair", "poor", "bad", "offline", "empty"].map((l) => levelText(l as never)),
    ).toEqual(["Good", "Fair", "Poor", "Bad", "No signal", "No sensor"]);
  });
});
