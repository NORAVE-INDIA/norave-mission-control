import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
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

  it("chooses how the product is sold from three choices, each with its hint, and saves it with the other fields", async () => {
    granted = ["catalog.view", "catalog.manage"];
    const user = userEvent.setup();
    show(product({ sell_state: "notify" }));
    const choice = screen.getByRole("combobox", { name: "How it is sold" });
    expect(choice).toHaveTextContent("Notify me");
    expect(screen.getByText("Shoppers leave their number or email to hear when it opens. They cannot buy yet.", { selector: "p" })).toBeInTheDocument();
    await user.click(choice);
    expect(await screen.findAllByRole("option")).toHaveLength(3);
    await user.click(screen.getByRole("option", { name: /Pre-order/ }));
    expect(screen.getByText("Shoppers reserve pieces of an open batch. With no batch open, they leave their details for the next one.", { selector: "p" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save" })).toBeEnabled();
  });

  it("a viewer sees how it is sold but cannot change it", () => {
    granted = ["catalog.view"];
    show(product({ sell_state: "ready" }));
    expect(screen.getByRole("combobox", { name: "How it is sold" })).toBeDisabled();
    expect(screen.getByRole("combobox", { name: "How it is sold" })).toHaveTextContent("Ready to ship");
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
