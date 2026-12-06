import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { CardMaker } from "./card-maker";

const start = {
  brand: "NORAVÉ",
  card: { name: "QA Owner", title: "", subtext: "ESTD 2026", tagline: "Western Couture", phone: "", email: "care@norave.in", shop: "norave.in", instagram: "@norave.india" },
};

beforeEach(() => {
  vi.stubGlobal("URL", Object.assign(URL, { createObjectURL: vi.fn(() => "blob:card"), revokeObjectURL: vi.fn() }));
});
afterEach(() => vi.unstubAllGlobals());

function show(post: () => [number, unknown]) {
  const api = stubApi([(url, init) => (url.includes("/v1/tools/card") ? (init.method === "POST" ? post() : [200, start]) : undefined)]);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <CardMaker />
    </QueryClientProvider>,
  );
  return api;
}

describe("the visiting card", () => {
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
