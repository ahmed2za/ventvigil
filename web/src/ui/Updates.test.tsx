import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApiError, type Client } from "../api/client";
import type { Release, Rollout } from "../domain/types";
import { device, T0 } from "../testing/fixtures";
import { Updates } from "./Updates";

const releases: Release[] = [
  { version: "1.2.0", sha256: "b", size: 655348, uploaded_at: T0 },
  { version: "1.1.0", sha256: "a", size: 655348, uploaded_at: T0 },
];
const running: Rollout = {
  version: "1.2.0",
  percent: 10,
  budget: 0,
  state: "running",
  started_at: T0,
  devices: [
    { device: "d1", outcome: "updated" },
    { device: "gone", outcome: "pending" },
  ],
};

function setup(rollout: Rollout | null, list = releases) {
  const client = {
    releases: vi.fn(() => Promise.resolve(list)),
    rollout: vi.fn(() => Promise.resolve(rollout)),
    uploadFirmware: vi.fn(() => Promise.resolve(releases[0])),
    startRollout: vi.fn(() => Promise.resolve(running)),
    advanceRollout: vi.fn(() => Promise.resolve(running)),
    haltRollout: vi.fn(() => Promise.resolve(running)),
  };
  render(
    <Updates
      client={client as unknown as Client}
      devices={{ d1: device("d1", "a") }}
      rooms={[{ id: "a", name: "Bedroom" }]}
      now={Date.parse(T0)}
    />,
  );
  return client;
}

describe("Updates", () => {
  it("shows the sensors of a running rollout and moves it on", async () => {
    const client = setup(running);
    expect(await screen.findByRole("heading", { name: "Version 1.2.0" })).toBeInTheDocument();
    expect(screen.getByRole("row", { name: "Bedroom d1 Updated" })).toBeInTheDocument();
    expect(screen.getByRole("row", { name: "No room gone Waiting" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Start a rollout" })).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Go to 50%" }));
    expect(client.advanceRollout).toHaveBeenCalledOnce();
    await userEvent.click(screen.getByRole("button", { name: "Stop rollout" }));
    expect(client.haltRollout).toHaveBeenCalledOnce();
  });

  it("says why a rollout cannot move on", async () => {
    const client = setup(running);
    client.advanceRollout.mockRejectedValue(new ApiError(409, "d1 is still updating"));
    await userEvent.click(await screen.findByRole("button", { name: "Go to 50%" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("d1 is still updating");
  });

  it("has no further stage at 100%", async () => {
    setup({ ...running, percent: 100 });
    await screen.findByRole("button", { name: "Stop rollout" });
    expect(screen.queryByRole("button", { name: /^Go to/ })).not.toBeInTheDocument();
  });

  it("starts with the newest version unless another is chosen", async () => {
    const client = setup({ ...running, state: "halted" });
    await userEvent.click(await screen.findByRole("button", { name: "Start with 10%" }));
    expect(client.startRollout).toHaveBeenLastCalledWith("1.2.0", 0);

    await userEvent.selectOptions(screen.getByLabelText("Version"), "1.1.0");
    await userEvent.clear(screen.getByLabelText("Failures allowed"));
    await userEvent.type(screen.getByLabelText("Failures allowed"), "2");
    await userEvent.click(screen.getByRole("button", { name: "Start with 10%" }));
    expect(client.startRollout).toHaveBeenLastCalledWith("1.1.0", 2);
  });

  it("uploads an image", async () => {
    const client = setup(null, []);
    expect(await screen.findByText("No update has been rolled out yet.")).toBeInTheDocument();
    const file = new File(["bin"], "ventvigil.bin");
    await userEvent.upload(screen.getByLabelText(/^Signed image/), file);
    // jsdom does not count the file as chosen, so a click would stop at "required".
    fireEvent.submit(screen.getByRole("button", { name: "Upload" }));
    expect(client.uploadFirmware).toHaveBeenCalledWith(file);
    expect(await screen.findByText("Version 1.2.0 is uploaded.")).toBeInTheDocument();
  });
});
