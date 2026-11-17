import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";

import { THEME_COOKIE } from "@/lib/theme/theme";

import { ThemeSwitch } from "./theme-switch";

function reset() {
  document.cookie = `${THEME_COOKIE}=; Path=/; Max-Age=0`;
  document.documentElement.removeAttribute("data-theme");
  document.documentElement.removeAttribute("data-theme-pref");
}

async function open() {
  const user = userEvent.setup();
  render(<ThemeSwitch />);
  await user.click(screen.getByRole("button", { name: /change theme/i }));
  return user;
}

describe("ThemeSwitch", () => {
  beforeEach(reset);

  it("shows only a button until it is pressed, then a small switch", async () => {
    render(<ThemeSwitch />);
    expect(screen.queryByRole("switch")).not.toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole("button", { name: "Theme: Device. Change theme" }));
    expect(await screen.findByRole("switch", { name: "Dark theme" })).toHaveAttribute("aria-checked", "false");
    expect(screen.getByRole("button", { name: "Match device" })).toHaveAttribute("aria-pressed", "true");
  });

  it("rocking the switch turns the page dark as the rocker lands, and saves it", async () => {
    const user = await open();
    const rocker = await screen.findByRole("switch", { name: "Dark theme" });
    await user.click(rocker);
    expect(rocker).toHaveAttribute("aria-checked", "true");
    await waitFor(() => expect(document.documentElement.dataset.theme).toBe("dark"));
    expect(document.documentElement.dataset.themePref).toBe("dark");
    expect(document.cookie).toContain(`${THEME_COOKIE}=dark`);
    expect(screen.getByRole("button", { name: "Match device" })).toHaveAttribute("aria-pressed", "false");
  });

  it("works from the keyboard, and a choice made just before closing still sticks", async () => {
    const user = await open();
    const rocker = await screen.findByRole("switch", { name: "Dark theme" });
    rocker.focus();
    await user.keyboard(" ");
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("switch")).not.toBeInTheDocument());
    // the switch folds away at once; the choice still lands when the rocker would have
    await waitFor(() => expect(document.documentElement.dataset.theme).toBe("dark"));
  });

  it("Match device hands the choice back to the phone or computer", async () => {
    document.documentElement.setAttribute("data-theme-pref", "dark");
    document.documentElement.setAttribute("data-theme", "dark");
    const user = await open();
    await user.click(await screen.findByRole("button", { name: "Match device" }));
    expect(document.documentElement.dataset.themePref).toBe("system");
    expect(screen.getByRole("button", { name: "Match device" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByText(/^(Light|Dark)$/)).toBeInTheDocument();
  });

  it("the button is at least a 44 px touch target", () => {
    render(<ThemeSwitch />);
    const button = screen.getByRole("button", { name: /change theme/i });
    expect(button.className).toMatch(/min-h-11/);
    expect(button.className).toMatch(/min-w-11/);
  });
});
