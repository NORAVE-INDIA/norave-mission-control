import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { CardMaker } from "./card-maker";

let canSave = true;
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: (p: string) => p === "content.edit" ? canSave : false }) }));

const start = {
  brand: "NORAVÉ",
  card: { name: "QA Owner", title: "", subtext: "ESTD 2026", tagline: "Western Couture", phone: "", email: "care@norave.in", shop: "norave.in", instagram: "@norave.india" },
};

beforeEach(() => {
  canSave = true;
  vi.stubGlobal("URL", Object.assign(URL, { createObjectURL: vi.fn(() => "blob:card"), revokeObjectURL: vi.fn() }));
});
afterEach(() => vi.unstubAllGlobals());

function show(post: () => [number, unknown]) {
  const api = stubApi([(url, init) => (url.includes("/v1/tools/card") ? (init.method === "POST" || init.method === "PUT" ? post() : [200, { ...start, defaults: start.card, version: 0 }]) : undefined)]);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <CardMaker />
    </QueryClientProvider>,
  );
  return api;
}

describe("the visiting card", () => {
  it("saves shared fields without the person's name and resets every field to its original default", async () => {
    const user = userEvent.setup();
    const shared = { ...start.card, title: "Partner", shop: "shop.example.com" };
    const { calls } = show(() => [200, { ...start, card: shared, defaults: start.card, version: 1 }]);
    await user.clear(await screen.findByLabelText("Name"));
    await user.type(screen.getByLabelText("Name"), "Temporary print name");
    await user.type(screen.getByLabelText("Title"), "Partner");
    await user.clear(screen.getByLabelText("Shop"));
    await user.type(screen.getByLabelText("Shop"), "shop.example.com");
    await user.click(screen.getByRole("button", { name: "Save defaults" }));
    expect(await screen.findByRole("status")).toHaveTextContent("Defaults saved for the team");
    const saved = calls.find((c) => c.init.method === "PUT")!;
    expect(JSON.parse(String(saved.init.body))).toEqual({ defaults: { title: "Partner", subtext: "ESTD 2026", tagline: "Western Couture", phone: "", email: "care@norave.in", shop: "shop.example.com", instagram: "@norave.india" }, version: 0 });
    expect(screen.getByLabelText("Name")).toHaveValue("Temporary print name");
    await user.click(screen.getByRole("button", { name: "Reset to defaults" }));
    expect(screen.getByLabelText("Name")).toHaveValue("QA Owner");
    expect(screen.getByLabelText("Shop")).toHaveValue("norave.in");
    expect(screen.getByLabelText("Title")).toHaveValue("");
    expect(calls.filter((c) => c.init.method === "PUT")).toHaveLength(1);
  });

  it("lets a viewer customise and reset a print without saving shared defaults", async () => {
    canSave = false;
    const user = userEvent.setup();
    show(() => [200, "png"]);
    await screen.findByLabelText("Name");
    expect(screen.queryByRole("button", { name: "Save defaults" })).not.toBeInTheDocument();
    expect(screen.getByText(/Only owners, admins and editors/)).toBeInTheDocument();
    await user.type(screen.getByLabelText("Title"), "Partner");
    await user.click(screen.getByRole("button", { name: "Reset to defaults" }));
    expect(screen.getByLabelText("Title")).toHaveValue("");
  });

  it("keeps edits when a newer shared version refuses the save", async () => {
    const user = userEvent.setup();
    show(() => error(409, "CARD_DEFAULTS_CHANGED", "Someone saved newer card defaults."));
    await user.type(await screen.findByLabelText("Title"), "Partner");
    await user.click(screen.getByRole("button", { name: "Save defaults" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Someone saved newer card defaults.");
    expect(screen.getByLabelText("Title")).toHaveValue("Partner");
    await user.click(screen.getByRole("button", { name: "Load saved defaults" }));
    expect(await screen.findByRole("status")).toHaveTextContent("Saved defaults loaded.");
    expect(screen.getByLabelText("Title")).toHaveValue("");
  });

  it("starts from the person and the brand's contact, then shows both sides", async () => {
    const user = userEvent.setup();
    const { calls } = show(() => [200, "png"]);
    expect(await screen.findByLabelText("Name")).toHaveValue("QA Owner");
    expect(screen.getByLabelText("Shop")).toHaveValue("norave.in");
    await user.type(screen.getByLabelText("Title"), "Partner");
    await user.click(screen.getByRole("button", { name: "Show the card" }));
    expect(await screen.findByRole("img", { name: "The card's front" })).toBeInTheDocument();
    expect(screen.getByRole("img", { name: "The card's back" })).toBeInTheDocument();
    const posts = calls.filter((c) => c.init.method === "POST");
    expect(posts.map((c) => c.url).sort()).toEqual([expect.stringContaining("format=back"), expect.stringContaining("format=front")]);
    expect(JSON.parse(String(posts[0].init.body))).toMatchObject({ name: "QA Owner", title: "Partner" });
  });

  it("puts the server's refusal on its field", async () => {
    const user = userEvent.setup();
    show(() => error(400, "VALIDATION", "Please check the card.", { phone: "Use a phone number with at least 8 digits, like +91 98765 43210." }));
    await user.type(await screen.findByLabelText("Phone"), "123");
    await user.click(screen.getByRole("button", { name: "Print PDF" }));
    expect(await screen.findByText(/at least 8 digits/)).toBeInTheDocument();
    expect(screen.getByLabelText("Phone")).toHaveAttribute("aria-invalid", "true");
  });
});
