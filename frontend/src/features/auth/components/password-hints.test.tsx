import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { PasswordHints } from "./password-hints";

describe("PasswordHints", () => {
  it("shows both rules as not yet done for an empty password", () => {
    render(<PasswordHints password="" email="akash@norave.in" />);
    expect(screen.getByText(/12 to 128 characters/)).toHaveTextContent("not yet");
    expect(screen.getByText(/first part of your email/)).toHaveTextContent("not yet");
  });
  it("ticks the length rule live", () => {
    const { rerender } = render(<PasswordHints password="short" email="akash@norave.in" />);
    expect(screen.getByText(/12 to 128 characters/)).toHaveTextContent("not yet");
    rerender(<PasswordHints password="a-long-enough-one" email="akash@norave.in" />);
    expect(screen.getByText(/12 to 128 characters/)).toHaveTextContent("done");
  });
  it("fails the email rule when the password contains it, in any case", () => {
    render(<PasswordHints password="My-AKASH-password-1" email="akash@norave.in" />);
    expect(screen.getByText(/first part of your email/)).toHaveTextContent("not yet");
    expect(screen.getByText(/12 to 128 characters/)).toHaveTextContent("done");
  });
  it("is a labelled list for screen readers", () => {
    render(<PasswordHints password="x" email="a@b.co" />);
    expect(screen.getByRole("list", { name: "Password rules" })).toBeInTheDocument();
  });
});
