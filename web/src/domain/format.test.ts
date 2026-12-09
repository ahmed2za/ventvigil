import { age, alertMetricName, formatNumber, formatValue, metricName, unit } from "./format";

describe("format", () => {
  it("formats values with units and fixed digits", () => {
    expect(formatValue("co2", 1234.6)).toBe("1,235 ppm");
    expect(formatValue("pm25", 4)).toBe("4.0 µg/m³");
    expect(formatNumber("temperature", 21.25)).toBe("21.3");
    expect(formatValue("humidity", 44.4)).toBe("44 %");
    expect(metricName("co2")).toBe("CO₂");
    expect(unit("pm25")).toBe("µg/m³");
    expect(alertMetricName("offline")).toBe("Sensor offline");
    expect(alertMetricName("pm25")).toBe("PM2.5");
  });

  it("describes age", () => {
    const now = Date.parse("2026-12-08T12:00:00Z");
    const at = (s: number) => new Date(now - s * 1000).toISOString();
    expect(age(at(2), now)).toBe("just now");
    expect(age(at(-30), now)).toBe("just now");
    expect(age(at(40), now)).toBe("40 s ago");
    expect(age(at(5 * 60), now)).toBe("5 min ago");
    expect(age(at(3 * 3600), now)).toBe("3 h ago");
    expect(age(at(3 * 86400), now)).toBe("3 d ago");
  });
});
