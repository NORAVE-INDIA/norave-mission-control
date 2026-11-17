import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";

import { NOTIFY_DEFAULTS, type NotifyValues } from "../lib/notify-form";
import { NotifyFields } from "./notify-fields";

function Harness({ errors = {}, disabled = false }: { errors?: Record<string, string>; disabled?: boolean }) {
  const [values, setValues] = useState<NotifyValues>({ button: "", line: "", done: "" });
  return <NotifyFields values={values} errors={errors} disabled={disabled} onChange={setValues} />;
}

describe("Notify me words", () => {
  it("shows the store's defaults as faint placeholders and counts what is typed", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    expect(screen.getByLabelText("Button")).toHaveAttribute("placeholder", NOTIFY_DEFAULTS.button);
    expect(screen.getByLabelText("Thank you line")).toHaveAttribute("placeholder", NOTIFY_DEFAULTS.done);
    expect(screen.getByText("0 of 30")).toBeInTheDocument();
    await user.type(screen.getByLabelText("Button"), "Tell me");
    expect(screen.getByText("7 of 30")).toBeInTheDocument();
  });

  it("shows the server's refusal on the right box and switches off for a viewer", () => {
    render(<Harness errors={{ "notify.done": "Keep the thank you line to 120 characters or fewer." }} disabled />);
    expect(screen.getByText("Keep the thank you line to 120 characters or fewer.")).toBeInTheDocument();
    expect(screen.getByLabelText("Button")).toBeDisabled();
  });
});
