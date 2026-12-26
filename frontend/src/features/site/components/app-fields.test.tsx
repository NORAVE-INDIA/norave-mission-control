import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";

import { APP_GROUPS, APP_WORDS } from "../lib/app-form";
import { AppFields } from "./app-fields";

vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor("content.edit") }));

const DEFAULTS = { on: false, words: { title: "Keep NORAVÉ close", share: "Tap Share" } };

/** Opens every folded group of steps. */
const openAll = () => screen.getAllByRole("button", { expanded: false }).filter((b) => b.hasAttribute("aria-controls")).forEach((b) => fireEvent.click(b));

describe("Home Screen app card", () => {
  it("keeps the steps folded until opened, then shows every word once under its heading, with the store's own words faint inside", () => {
    const { container } = render(<AppFields values={{ on: false, words: {} }} errors={{}} disabled={false} onChange={() => {}} defaults={DEFAULTS} />);
    expect(screen.queryByLabelText("Share")).not.toBeInTheDocument();
    openAll();
    const shown = [...container.querySelectorAll("[data-site-field^='app.']")].map((el) => el.getAttribute("data-site-field"));
    expect(shown.sort()).toEqual(APP_WORDS.map((w) => `app.${w.key}`).sort());
    for (const g of APP_GROUPS) expect(screen.getByRole("group", { name: g.title })).toBeInTheDocument();
    expect(screen.getByLabelText("Title")).toHaveAttribute("placeholder", "Keep NORAVÉ close");
  });

  it("starts hidden, and says what showing it does", () => {
    const onChange = vi.fn();
    const { rerender } = render(<AppFields values={{ on: false, words: { title: "Close by" } }} errors={{}} disabled={false} onChange={onChange} />);
    expect(screen.getByText(/Hidden/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("switch", { name: "Offer the Home Screen app on the store" }));
    expect(onChange).toHaveBeenCalledWith({ on: true, words: { title: "Close by" } });
    rerender(<AppFields values={{ on: true, words: {} }} errors={{}} disabled={false} onChange={onChange} />);
    expect(screen.getByText(/Shown to shoppers/)).toBeInTheDocument();
  });

  it("offers the AI menu on the selling lines only, never on a step that names the phone's button", () => {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <AppFields values={{ on: true, words: { title: "Close by", share: "Press Share" } }} errors={{}} disabled={false} onChange={() => {}} defaults={DEFAULTS} canRestore />
      </QueryClientProvider>,
    );
    openAll();
    expect(screen.getByRole("button", { name: "Restore the default Share" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "AI help with Title" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "AI help with Share" })).not.toBeInTheDocument();
  });

  it("cannot be changed by someone who only looks", () => {
    const { container } = render(<AppFields values={{ on: true, words: {} }} errors={{}} disabled onChange={() => {}} defaults={DEFAULTS} />);
    openAll();
    expect(screen.getByRole("switch")).toHaveAttribute("aria-disabled", "true");
    for (const el of container.querySelectorAll("input:not([type=checkbox]), textarea")) expect(el).toBeDisabled();
  });

  it("opens a folded group by itself when one of its words has a problem", () => {
    render(<AppFields values={{ on: true, words: { mac: "a".repeat(121) } }} errors={{ "app.mac": "Keep this to 120 characters or fewer." }} disabled={false} onChange={() => {}} />);
    expect(screen.getByLabelText("Safari on a Mac")).toBeInTheDocument();
    expect(screen.getByText("Keep this to 120 characters or fewer.")).toBeInTheDocument();
    expect(screen.queryByLabelText("Menu, iOS 27")).not.toBeInTheDocument();
  });
});
