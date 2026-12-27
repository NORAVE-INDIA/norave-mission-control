import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { JourneysLine, journeysText } from "./journeys-line";

const state = vi.hoisted(() => ({ see: true, canSwitch: true, items: [] as { title: string; on: boolean }[] }));
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: () => state.see }) }));
vi.mock("../api/journeys", () => ({
  NO_SWITCH: "Only owners and admins switch journeys on or off.",
  useJourneys: () => ({ data: { items: state.items, can_switch: state.canSwitch }, error: null }),
}));

beforeEach(() => Object.assign(state, { see: true, canSwitch: true, items: [{ title: "Welcome", on: true }, { title: "Win back", on: false }] }));

describe("Helpful emails on the dashboard", () => {
  it("names the ones that are off and opens Journeys", () => {
    render(<JourneysLine />);
    expect(screen.getByText("1 of 2 is off: Win back")).toBeVisible();
    expect(screen.getByRole("link", { name: "Open Journeys" })).toHaveAttribute("href", "/campaigns?tab=journeys");
    expect(screen.queryByText(/Only owners and admins/)).toBeNull();
  });

  it("says who can switch them to a person who cannot, and is not shown to a role that does not see campaigns", () => {
    state.canSwitch = false;
    const { unmount } = render(<JourneysLine />);
    expect(screen.getByText("Only owners and admins switch journeys on or off.")).toBeVisible();
    unmount();
    state.see = false;
    const { container } = render(<JourneysLine />);
    expect(container).toBeEmptyDOMElement();
  });

  it("says so when all are on", () => {
    expect(journeysText([{ title: "Welcome", on: true }, { title: "Win back", on: true }])).toBe("All 2 are on");
  });
});
