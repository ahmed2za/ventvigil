import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { Plan } from "../domain/plan";
import { roomStatus } from "../domain/status";
import { alert, device, reading } from "../testing/fixtures";
import { FloorPlan } from "./FloorPlan";

const plan: Plan = {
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
    { room: "b", x: 100, y: 0, w: 100, h: 100 },
    { room: "c", x: 0, y: 100, w: 100, h: 100 },
    { room: "hall", x: 200, y: 0, w: 100, h: 200 },
  ],
};
const rooms = [
  { id: "a", name: "Bedroom" },
  { id: "b", name: "Kitchen" },
  { id: "c", name: "Study" },
];
const devices = [
  device("d1", "a", reading("d1", 1350, undefined, "poor")),
  device("d2", "b", reading("d2", 500)),
  device("d3", "c", reading("d3", 500), true),
];
const alerts = [alert(1, "d1", "co2", 1350)];
const statuses = new Map(rooms.map((r) => [r.id, roomStatus(r.id, devices, alerts)]));

function setup(selected: string | null = null) {
  const onSelect = vi.fn();
  render(
    <FloorPlan
      plan={plan}
      rooms={rooms}
      statuses={statuses}
      selected={selected}
      onSelect={onSelect}
    />,
  );
  return onSelect;
}

describe("FloorPlan", () => {
  it("names each room with its state, value and alerts", () => {
    setup();
    expect(
      screen.getByRole("button", { name: "Bedroom, Poor, CO₂ 1,350 ppm, 1 open alert" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Kitchen, Good, CO₂ 500 ppm" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Study, No signal" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /hall/i })).not.toBeInTheDocument();
  });

  it("keeps one room in the tab order and moves with arrow keys", async () => {
    const onSelect = setup();
    const bedroom = screen.getByRole("button", { name: /^Bedroom/ });
    expect(bedroom).toHaveAttribute("tabindex", "0");
    expect(screen.getByRole("button", { name: /^Kitchen/ })).toHaveAttribute("tabindex", "-1");

    await userEvent.tab();
    expect(bedroom).toHaveFocus();
    await userEvent.keyboard("{ArrowRight}");
    expect(screen.getByRole("button", { name: /^Kitchen/ })).toHaveFocus();
    await userEvent.keyboard("{ArrowLeft}{ArrowDown}");
    expect(screen.getByRole("button", { name: /^Study/ })).toHaveFocus();
    await userEvent.keyboard("{Enter}");
    expect(onSelect).toHaveBeenCalledWith("c");
  });

  it("marks the selected room and selects on click", async () => {
    const onSelect = setup("b");
    expect(screen.getByRole("button", { name: /^Kitchen/ })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    await userEvent.click(screen.getByRole("button", { name: /^Bedroom/ }));
    expect(onSelect).toHaveBeenCalledWith("a");
  });
});
