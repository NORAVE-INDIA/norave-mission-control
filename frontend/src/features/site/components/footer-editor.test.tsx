import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { error, stubApi } from "@/test/api-mock";

import { siteSchema, type Site } from "../api/schemas";
import { SiteEditor } from "./site-editor";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({
  useSession: () => sessionFor(...granted),
}));
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  usePathname: () => "/site",
  useSearchParams: () => new URLSearchParams(),
}));

const INSTA = "https://www.instagram.com/norave.india";

function site(footer: Record<string, unknown> = {}): Site {
  return siteSchema.parse({
    seo: { title: "NORAVE", title_template: "%s | NORAVE", description: "" },
    brand: { name: "NORAVE", tagline: "" },
    home: {
      eyebrow: "Autumn",
      headline: "Boots made to last",
      body: "Hand finished.",
      cta: null,
      hero: null,
    },
    footer: { note: "", social: [], columns: [], ...footer },
    draft_revision: 3,
    published_version: 1,
    readiness: [],
  });
}

function show(s: Site) {
  render(
    <QueryClientProvider
      client={
        new QueryClient({
          defaultOptions: {
            queries: { retry: false },
            mutations: { retry: false },
          },
        })
      }
    >
      <SiteEditor site={s} />
    </QueryClientProvider>,
  );
}

const footerCard = () => within(screen.getByRole("region", { name: "Footer" }));
const preview = () =>
  within(screen.getByRole("region", { name: "Footer preview" }));

beforeEach(() => {
  granted = ["content.view", "content.edit", "publish.run"];
});
afterEach(() => vi.unstubAllGlobals());

describe("footer editor", () => {
  it("builds a footer: a social link, a column, a link that waits switched off, and saves it all", async () => {
    // It types a lot: no pause between keys, so a busy test machine never runs it past the time limit.
    const user = userEvent.setup({ delay: null });
    const { calls } = stubApi([
      (url, init) =>
        url.endsWith("/v1/site/draft") && init.method === "PUT"
          ? [200, site()]
          : undefined,
    ]);
    show(site());
    const card = footerCard();

    await user.type(card.getByLabelText("Note"), "Made with care.");
    await user.click(card.getByRole("button", { name: "Add a social link" }));
    await user.type(
      card.getByLabelText("Address of the Instagram page"),
      INSTA,
    );
    await user.click(card.getByRole("button", { name: "Add a column" }));
    await user.type(card.getByLabelText("Heading"), "Shop");
    await user.click(card.getByRole("button", { name: "Add a link" }));
    await user.type(card.getByLabelText("Link text"), "Cowboy hats");
    await user.type(card.getByLabelText("Goes to"), "/collections/cowboy-hats");

    // A new link starts off: the editor says so, and the preview leaves it (and its empty column) out.
    expect(
      card.getByText("Hidden until its page is on the store"),
    ).toBeInTheDocument();
    expect(preview().queryByText("Cowboy hats")).not.toBeInTheDocument();
    expect(preview().getByText("Instagram")).toBeInTheDocument();
    expect(preview().getByText("Made with care.")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(JSON.parse(String(calls[0].init.body)).footer).toEqual({
      note: "Made with care.",
      social: [{ network: "instagram", href: INSTA }],
      columns: [
        {
          title: "Shop",
          links: [
            {
              label: "Cowboy hats",
              href: "/collections/cowboy-hats",
              on: false,
            },
          ],
        },
      ],
    });
  }, 30_000);

  it("shows a link in the preview once it is switched on", async () => {
    const user = userEvent.setup();
    stubApi([]);
    show(
      site({
        columns: [
          {
            title: "Shop",
            links: [
              {
                label: "Leather belts",
                href: "/products/classic-leather-belt",
                on: false,
              },
            ],
          },
        ],
      }),
    );
    expect(preview().queryByText("Leather belts")).not.toBeInTheDocument();
    await user.click(
      footerCard().getByRole("switch", {
        name: "Show Leather belts on the store",
      }),
    );
    expect(preview().getByText("Leather belts")).toBeInTheDocument();
    expect(footerCard().getByText("Shown on the store")).toBeInTheDocument();
  });

  it("moves and removes links, and the preview follows", async () => {
    const user = userEvent.setup();
    stubApi([]);
    show(
      site({
        columns: [
          {
            title: "Help",
            links: [
              { label: "Shipping", href: "/", on: true },
              { label: "Returns", href: "/", on: true },
            ],
          },
        ],
      }),
    );
    await user.click(
      footerCard().getByRole("button", { name: "Move Shipping down" }),
    );
    expect(
      preview()
        .getAllByText(/Shipping|Returns/)
        .map((n) => n.textContent),
    ).toEqual(["Returns", "Shipping"]);
    await user.click(
      footerCard().getByRole("button", { name: "Remove Returns" }),
    );
    expect(preview().queryByText("Returns")).not.toBeInTheDocument();
  });

  it("a new social row picks a network not used yet, and a sixth column cannot be added", async () => {
    const user = userEvent.setup();
    stubApi([]);
    const five = Array.from({ length: 5 }, (_, i) => ({
      title: `C${i}`,
      links: [],
    }));
    show(
      site({ social: [{ network: "instagram", href: INSTA }], columns: five }),
    );
    await user.click(
      footerCard().getByRole("button", { name: "Add a social link" }),
    );
    expect(
      footerCard().getByLabelText("Address of the Amazon page"),
    ).toBeInTheDocument();
    expect(
      footerCard().getByRole("button", { name: "Add a column" }),
    ).toBeDisabled();
  });

  it("refuses an Instagram link to another site on save, on its own field, without calling the server", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([]);
    show(site());
    await user.click(
      footerCard().getByRole("button", { name: "Add a social link" }),
    );
    const href = footerCard().getByLabelText("Address of the Instagram page");
    await user.type(href, "https://evil.test/instagram.com");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(href).toHaveAttribute("aria-invalid", "true");
    expect(
      footerCard().getByText(/Paste the https address of the Instagram page/),
    ).toBeInTheDocument();
    expect(calls).toHaveLength(0);
  });

  it("puts a refusal from the server on the footer field it names", async () => {
    const user = userEvent.setup();
    stubApi([
      (url) =>
        url.endsWith("/v1/site/draft")
          ? error(400, "VALIDATION", "Please check the highlighted fields.", {
              "footer.columns.0.links.0.href": "Use a page on this store.",
            })
          : undefined,
    ]);
    show(
      site({
        columns: [
          {
            title: "Help",
            links: [{ label: "Shipping", href: "/shipping", on: false }],
          },
        ],
      }),
    );
    await user.type(footerCard().getByLabelText("Note"), "x");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(
      await footerCard().findByText("Use a page on this store."),
    ).toBeInTheDocument();
    expect(footerCard().getByLabelText("Goes to")).toHaveAttribute(
      "aria-invalid",
      "true",
    );
  });

  it("a person who may only look sees the footer but cannot change it", () => {
    granted = ["content.view"];
    stubApi([]);
    show(
      site({
        note: "Made with care.",
        social: [{ network: "instagram", href: INSTA }],
      }),
    );
    expect(footerCard().getByLabelText("Note")).toBeDisabled();
    expect(
      footerCard().getByRole("button", { name: "Add a social link" }),
    ).toBeDisabled();
  });
});
