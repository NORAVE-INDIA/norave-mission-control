import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { DateField, dayLabel, monthGrid } from "./date-field";

describe("DateField", () => {
  it("shows the day in words and picks a day from the month", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<DateField label="Day it arrived" value="2026-12-02" onChange={onChange} />);
    await user.click(screen.getByRole("button", { name: /Day it arrived: 2 Dec 2026/ }));
    expect(await screen.findByRole("grid", { name: "December 2026" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /^5 Dec 2026/ }));
    expect(onChange).toHaveBeenCalledWith("2026-12-05");
  });

  it("moves with the keyboard: a day, a week and a month", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<DateField label="Day" value="2026-12-02" onChange={onChange} />);
    await user.click(screen.getByRole("button", { name: /Day: 2 Dec 2026/ }));
    await screen.findByRole("grid");
    screen.getByRole("button", { name: /^2 Dec 2026/ }).focus();
    await user.keyboard("{ArrowRight}{ArrowDown}");
    expect(screen.getByRole("button", { name: /^10 Dec 2026/ })).toHaveFocus();
    await user.keyboard("{PageDown}");
    expect(await screen.findByRole("grid", { name: "January 2027" })).toBeInTheDocument();
    await user.keyboard("{Enter}");
    expect(onChange).toHaveBeenCalledWith("2027-01-10");
  });

  it("never offers a day outside min and max, and a filter can be cleared", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<DateField label="To" value="2026-12-10" min="2026-12-05" max="2026-12-20" clearable onChange={onChange} />);
    await user.click(screen.getByRole("button", { name: /To: 10 Dec 2026/ }));
    await screen.findByRole("grid");
    // A day may read "…, today" on the day the test runs, so the names match from the start.
    expect(screen.getByRole("button", { name: /^4 Dec 2026/ })).toBeDisabled();
    expect(screen.getByRole("button", { name: /^21 Dec 2026/ })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Previous month" })).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Clear" }));
    expect(onChange).toHaveBeenCalledWith("");
  });

  it("an empty field says so in plain words", () => {
    render(<DateField label="From" value="" placeholder="Any day" onChange={() => {}} />);
    expect(screen.getByRole("button", { name: /From: not set/ })).toHaveTextContent("Any day");
  });
});

describe("date helpers", () => {
  it("writes a day in words and lays a month out Monday first", () => {
    expect(dayLabel("2026-12-02")).toBe("2 Dec 2026");
    const weeks = monthGrid("2026-12-15");
    expect(weeks[0][0]).toBe("2026-11-30"); // 1 Dec 2026 is a Tuesday
    expect(weeks.at(-1)?.at(-1)).toBe("2027-01-03");
    expect(weeks.every((w) => w.length === 7)).toBe(true);
  });
});
