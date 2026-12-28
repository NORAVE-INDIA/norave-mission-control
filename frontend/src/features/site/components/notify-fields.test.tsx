import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render as plainRender, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";

import { NO_NOTIFY, type NotifyValues } from "../lib/notify-form";
import { NotifyFields } from "./notify-fields";

const render = (ui: React.ReactElement) => plainRender(<QueryClientProvider client={new QueryClient()}>{ui}</QueryClientProvider>);

const DEFAULTS = { ...NO_NOTIFY, size_button: "Tell me when it is back", button: "Tell me when it opens", line: "We use this only to tell you when it opens.", done: "You are on the list." };

function Harness({ errors = {}, disabled = false, canRestore = true }: { errors?: Record<string, string>; disabled?: boolean; canRestore?: boolean }) {
  const [values, setValues] = useState<NotifyValues>(NO_NOTIFY);
  return <NotifyFields values={values} errors={errors} disabled={disabled} onChange={setValues} defaults={DEFAULTS} canRestore={canRestore} />;
}

describe("Notify me words", () => {
  it("shows the store's defaults as faint placeholders and counts what is typed", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    expect(screen.getByLabelText("Button")).toHaveAttribute("placeholder", DEFAULTS.button);
    expect(screen.getByLabelText("Thank you line")).toHaveAttribute("placeholder", DEFAULTS.done);
    expect(screen.getByLabelText("Button on a sold out size")).toHaveAttribute("placeholder", DEFAULTS.size_button);
    expect(screen.getAllByText("0 of 30")).toHaveLength(2);
    await user.type(screen.getByLabelText("Button"), "Tell me");
    expect(screen.getByText("7 of 30")).toBeInTheDocument();
  });

  it("puts the default words into a box after asking, and offers nothing on an empty box that already shows them (Phase D)", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    expect(screen.queryByRole("button", { name: /restore the default/i })).toBeNull();
    await user.type(screen.getByLabelText("Button"), "Ping me");
    await user.click(screen.getByRole("button", { name: "Restore the default Button" }));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Restore default" }));
    expect(screen.getByLabelText("Button")).toHaveValue(DEFAULTS.button);
  });

  it("shows the server's refusal on the right box and switches off for a viewer", () => {
    render(<Harness errors={{ "notify.done": "Keep the thank you line to 120 characters or fewer." }} disabled canRestore={false} />);
    expect(screen.queryByRole("button", { name: /restore the default/i })).toBeNull();
    expect(screen.getByText("Keep the thank you line to 120 characters or fewer.")).toBeInTheDocument();
    expect(screen.getByLabelText("Button")).toBeDisabled();
  });
});
