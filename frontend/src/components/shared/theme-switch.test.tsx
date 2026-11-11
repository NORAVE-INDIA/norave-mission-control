import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { ThemeSwitch } from "./theme-switch";

describe("ThemeSwitch", () => {
  it("offers Light, Dark and Device as a radio group and keeps two switches in step", async () => {
    const user = userEvent.setup();
    render(
      <>
        <ThemeSwitch />
        <ThemeSwitch withLabels />
      </>,
    );
    const groups = screen.getAllByRole("radiogroup", { name: "Theme" });
    expect(groups).toHaveLength(2);

    const [darkA] = screen.getAllByRole("radio", { name: "Dark" });
    await user.click(darkA);
    for (const r of screen.getAllByRole("radio", { name: "Dark" })) {
      expect(r).toHaveAttribute("aria-checked", "true");
    }
    expect(document.documentElement.dataset.theme).toBe("dark");

    await user.click(screen.getAllByRole("radio", { name: "Device" })[1]);
    for (const r of screen.getAllByRole("radio", { name: "Device" })) {
      expect(r).toHaveAttribute("aria-checked", "true");
    }
  });

  it("buttons are at least 44 px touch targets", () => {
    render(<ThemeSwitch />);
    for (const r of screen.getAllByRole("radio")) {
      expect(r.className).toMatch(/min-h-11/);
      expect(r.className).toMatch(/min-w-11/);
    }
  });
});
