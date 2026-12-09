import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { SignIn } from "./SignIn";

describe("SignIn", () => {
  it("submits the typed credentials", async () => {
    const submit = vi.fn(() => Promise.resolve());
    render(<SignIn error={null} onSubmit={submit} />);
    await userEvent.type(screen.getByLabelText("Email"), "owner@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "correct horse battery");
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    expect(submit).toHaveBeenCalledWith("owner@example.com", "correct horse battery");
  });

  it("announces an error", () => {
    render(<SignIn error="invalid or expired credentials" onSubmit={() => Promise.resolve()} />);
    expect(screen.getByRole("alert")).toHaveTextContent("invalid or expired credentials");
  });
});
