import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { product, sessionFor } from "../test/fixtures";
import { ProductEditorBody } from "./product-editor-body";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/products/p1", useSearchParams: () => new URLSearchParams() }));

function show(p = product()) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ProductEditorBody product={p} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  granted = [];
});

describe("product editor", () => {
  it("a viewer sees everything read only: fields off, no Save bar, no add buttons, a banner saying why", () => {
    granted = ["catalog.view"];
    show();
    expect(screen.getByLabelText("Name")).toBeDisabled();
    expect(screen.getByLabelText("Name")).toHaveValue("Classic felt hat");
    expect(screen.queryByRole("button", { name: "Save" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Add images" })).not.toBeInTheDocument();
    // The menu holds Version history for everyone, and Duplicate and Delete only for people who manage products.
    expect(screen.getByRole("button", { name: "More actions" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Publish" })).not.toBeInTheDocument();
    expect(screen.getByText("Your role can look at products but not change them.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Set price" })).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Adjust" })).not.toBeInTheDocument();
  });

  it("an editor can edit basics and sees prices read only", () => {
    granted = ["catalog.view", "catalog.manage"];
    show();
    expect(screen.getByLabelText("Name")).toBeEnabled();
    expect(screen.getByRole("button", { name: "Add images" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Set price" })).toBeDisabled();
    expect(screen.getByText("Only owners and admins change prices.")).toBeInTheDocument();
    // The Save bar comes up once something is typed.
    expect(screen.queryByRole("button", { name: "Save" })).not.toBeInTheDocument();
  });

  it("chooses how the product is sold from three cards, each saying what the shopper sees, and saves it with the other fields", async () => {
    granted = ["catalog.view", "catalog.manage"];
    const user = userEvent.setup();
    show(product({ sell_state: "notify" }));
    const cards = screen.getByRole("radiogroup", { name: "How it is sold" });
    expect(within(cards).getAllByRole("radio")).toHaveLength(3);
    expect(within(cards).getByRole("radio", { name: /Notify me/ })).toHaveAttribute("aria-checked", "true");
    expect(within(cards).getByText("Shoppers leave their number or email to hear when it opens. They cannot buy yet. With no price set, the store says Coming soon.")).toBeInTheDocument();
    await user.click(within(cards).getByRole("radio", { name: /Pre-order/ }));
    expect(within(cards).getByRole("radio", { name: /Pre-order/ })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByRole("button", { name: "Save" })).toBeEnabled();
  });

  it("the Sold as tile changes the same choice in place, and says it is not saved yet", async () => {
    granted = ["catalog.view", "catalog.manage"];
    const user = userEvent.setup();
    show(product({ sell_state: "notify" }));
    const glance = screen.getByRole("group", { name: "At a glance" });
    await user.click(within(glance).getByRole("button", { name: /Sold as/ }));
    const panel = await screen.findByRole("dialog", { name: "How it is sold" });
    await user.click(within(panel).getByRole("radio", { name: /Ready to ship/ }));
    expect(within(glance).getByRole("button", { name: /Sold as/ })).toHaveTextContent("Ready to ship");
    expect(within(glance).getByText("Not saved yet")).toBeInTheDocument();
    // Basics shows the same choice, and the Save bar is up.
    const basics = screen.getAllByRole("radiogroup", { name: "How it is sold" }).find((g) => !panel.contains(g))!;
    expect(within(basics).getByRole("radio", { name: /Ready to ship/ })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByRole("button", { name: "Save" })).toBeEnabled();
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog", { name: "How it is sold" })).not.toBeInTheDocument();
  });

  it("a viewer sees how it is sold but cannot change it, and the tile only goes to Basics", () => {
    granted = ["catalog.view"];
    show(product({ sell_state: "ready" }));
    const cards = screen.getByRole("radiogroup", { name: "How it is sold" });
    expect(within(cards).getByRole("radio", { name: /Ready to ship/ })).toHaveAttribute("aria-checked", "true");
    for (const r of within(cards).getAllByRole("radio")) expect(r).toBeDisabled();
    expect(screen.getByRole("button", { name: /Sold as/ })).toHaveTextContent("Go to Basics");
  });

  it("typing makes the changes unsaved, and Discard puts them back", async () => {
    granted = ["catalog.view", "catalog.manage"];
    const user = userEvent.setup();
    show();
    // Nothing typed: the header says Saved and the Save bar stays away.
    expect(screen.getByText("Saved")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Save" })).not.toBeInTheDocument();
    await user.type(screen.getByLabelText("Name"), " II");
    expect(screen.getAllByText("Unsaved changes").length).toBeGreaterThan(0);
    expect(screen.getByText("You have unsaved changes.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save" })).toBeEnabled();
    await user.click(screen.getByRole("button", { name: "Discard" }));
    expect(screen.getByLabelText("Name")).toHaveValue("Classic felt hat");
    await waitFor(() => expect(screen.queryByRole("button", { name: "Save" })).not.toBeInTheDocument());
  });

  it("an SEO title of 71 characters shows an error and the counter turns over the limit", async () => {
    granted = ["catalog.view", "catalog.manage"];
    const user = userEvent.setup();
    show();
    await user.click(screen.getByLabelText("SEO title"));
    await user.paste("x".repeat(71));
    expect(await screen.findByText("Keep the title to 70 characters.")).toBeInTheDocument();
    expect(screen.getByText("71 of 70")).toBeInTheDocument();
  });

  it("an ASIN of 8 characters says what is wanted, and a link shows the Amazon button", async () => {
    granted = ["catalog.view", "catalog.manage"];
    const user = userEvent.setup();
    show();
    await user.type(screen.getByLabelText("ASIN or amazon.in link"), "B0ABC123");
    expect(await screen.findByText("Paste the 10 character ASIN or an amazon.in product link.")).toBeInTheDocument();
    expect(screen.getByText("Not linked")).toBeInTheDocument();
    await user.clear(screen.getByLabelText("ASIN or amazon.in link"));
    await user.click(screen.getByLabelText("ASIN or amazon.in link"));
    await user.paste("https://www.amazon.in/dp/B0ABC12345?th=1");
    const link = await screen.findByRole("link", { name: /Buy on Amazon/ });
    expect(link).toHaveAttribute("href", "https://www.amazon.in/dp/B0ABC12345");
    expect(link).toHaveAttribute("target", "_blank");
  });

  it("lists what is missing, each as a link to its section", () => {
    granted = ["catalog.view"];
    show();
    expect(screen.getByRole("link", { name: "Add at least one image." })).toHaveAttribute("href", "#section-images");
    expect(screen.getByRole("link", { name: "Nothing is in stock." })).toHaveAttribute("href", "#section-stock");
  });

  it("locks the SKU prefix once variants exist, with the reason", () => {
    granted = ["catalog.view", "catalog.manage"];
    show();
    expect(screen.getByLabelText("SKU prefix")).toBeDisabled();
    expect(screen.getByText(/Locked because this product already has variants/)).toBeInTheDocument();
  });
});
