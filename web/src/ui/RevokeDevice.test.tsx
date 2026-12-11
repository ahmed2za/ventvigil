import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApiError, type Client } from "../api/client";
import { RevokeDevice } from "./RevokeDevice";

function setup() {
  const revoke = vi.fn(() => Promise.resolve());
  const onRevoked = vi.fn();
  render(
    <RevokeDevice device="d1" client={{ revoke } as unknown as Client} onRevoked={onRevoked} />,
  );
  return { revoke, onRevoked };
}

describe("RevokeDevice", () => {
  it("asks first, with the safe answer focused", async () => {
    const { revoke } = setup();
    await userEvent.click(screen.getByRole("button", { name: "Revoke this sensor" }));
    expect(screen.getByRole("button", { name: "Keep it" })).toHaveFocus();
    await userEvent.keyboard("{Enter}");
    expect(revoke).not.toHaveBeenCalled();
    expect(await screen.findByRole("button", { name: "Revoke this sensor" })).toBeInTheDocument();
  });

  it("revokes on the second click", async () => {
    const { revoke, onRevoked } = setup();
    await userEvent.click(screen.getByRole("button", { name: "Revoke this sensor" }));
    await userEvent.click(screen.getByRole("button", { name: "Revoke for good" }));
    expect(revoke).toHaveBeenCalledWith("d1");
    expect(onRevoked).toHaveBeenCalledOnce();
  });

  it("shows a failure and can try again", async () => {
    const { revoke, onRevoked } = setup();
    revoke.mockRejectedValueOnce(new ApiError(500, "internal error"));
    await userEvent.click(screen.getByRole("button", { name: "Revoke this sensor" }));
    await userEvent.click(screen.getByRole("button", { name: "Revoke for good" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("internal error");
    await userEvent.click(screen.getByRole("button", { name: "Revoke for good" }));
    expect(onRevoked).toHaveBeenCalledOnce();
  });
});
