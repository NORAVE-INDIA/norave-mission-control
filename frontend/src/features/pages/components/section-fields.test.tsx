import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { blankSection, type SectionValue } from "../lib/pages-form";
import { SectionFields } from "./section-fields";

import { sessionFor } from "@/features/catalog/test/fixtures";

vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor("content.edit") }));

const LINKS = { items: [{ kind: "product", label: "Classic belt", href: "/products/classic-belt" }] };

/** Holds the section in state so typing shows, and reports the latest value. */
function Harness({ start, errors = {}, seen }: { start: SectionValue; errors?: Record<string, string>; seen: (s: SectionValue) => void }) {
  const [s, setS] = useState(start);
  return (
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <SectionFields
        section={s}
        errors={errors}
        disabled={false}
        onChange={(patch) => {
          const next = { ...s, ...patch };
          setS(next);
          seen(next);
        }}
      />
    </QueryClientProvider>
  );
}

function show(type: string, over: Partial<SectionValue> = {}, errors: Record<string, string> = {}) {
  let last = { ...blankSection(type), ...over };
  render(<Harness start={last} errors={errors} seen={(s) => (last = s)} />);
  return () => last;
}

afterEach(() => vi.unstubAllGlobals());

describe("section fields by type", () => {
  it("hero: eyebrow, headline and body as Markdown with counts, a button and the house hat", async () => {
    stubApi([]);
    const get = show("hero", { headline: "Boots" });
    expect(screen.getByLabelText("Eyebrow")).toBeInTheDocument();
    expect(screen.getByLabelText("Body")).toBeInTheDocument();
    expect(screen.getByText("5 of 120")).toBeInTheDocument();
    expect(within(screen.getByRole("group", { name: "Formatting for the headline" })).getByRole("button", { name: "Bold" })).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("Headline"), { target: { value: "Boots made to last" } });
    expect(get().headline).toBe("Boots made to last");
    const hat = screen.getByRole("switch", { name: "Show the house hat beside the words" });
    expect(hat).toBeChecked();
    await userEvent.click(hat);
    expect(get().hat).toBe(false);
  });

  it("text: heading, Markdown text with link and list tools, a button and alignment", async () => {
    stubApi([]);
    const get = show("text");
    expect(screen.getByLabelText("Heading")).toBeInTheDocument();
    expect(screen.getByLabelText("Text")).toBeInTheDocument();
    expect(within(screen.getByRole("group", { name: "Formatting for the text" })).getByRole("button", { name: "Link" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("radio", { name: "Centre" }));
    expect(get().align).toBe("center");
  });

  it("the button shows the link rules and the server's own refusal", () => {
    stubApi([]);
    show("text", {}, { "cta.href": "Use a page on this store like /products or an https address.", cta: "Fill in both." });
    expect(screen.getByText("Use a page on this store like /products or an https address.")).toBeInTheDocument();
    expect(screen.getByText("Fill in both.")).toBeInTheDocument();
  });

  it("featured: picks a product by name and photo from the store's products", async () => {
    stubApi([(url) => (url.includes("/v1/site/links") ? ([200, LINKS] as [number, unknown]) : undefined)]);
    const get = show("featured");
    await userEvent.click(screen.getByRole("button", { name: /Product/ }));
    await userEvent.click(await within(await screen.findByRole("dialog")).findByRole("button", { name: /Classic belt/ }));
    expect(get().productSlug).toBe("classic-belt");
  });

  it("featured: warns about a product no longer on the store", async () => {
    stubApi([(url) => (url.includes("/v1/site/links") ? ([200, LINKS] as [number, unknown]) : undefined)]);
    show("featured", { productSlug: "old-boot" });
    expect(await screen.findByText(/This piece is not on the store now/)).toBeInTheDocument();
  });

  it("products: one optional heading", () => {
    stubApi([]);
    show("products");
    expect(screen.getByLabelText("Heading")).toBeInTheDocument();
    expect(screen.queryByLabelText("Headline")).not.toBeInTheDocument();
  });

  it("band and trending: nothing to write", () => {
    stubApi([]);
    show("band");
    expect(screen.getByText(/Nothing to write here/)).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
  });

  it("trending: leads to Trending, where its pieces are chosen and ordered", () => {
    stubApi([]);
    show("trending");
    expect(screen.getByRole("link", { name: /Choose and order its pieces in Trending/ })).toHaveAttribute("href", "/trending");
  });

  it("photo: the photograph with its focus steppers, a description and a caption", async () => {
    stubApi([]);
    const get = show("photo", { assetId: "a1", image: "https://m.test/a.webp", alt: "A tan boot", x: 40, y: 60 }, { alt: "Too long." });
    expect(screen.getByLabelText("Focus X")).toHaveValue(40);
    expect(screen.getByLabelText("Description of the photograph")).toHaveValue("A tan boot");
    expect(screen.getByText("Too long.")).toBeInTheDocument();
    expect(screen.getByLabelText("Caption")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Focus X up by 5" }));
    expect(get().x).toBe(45);
    await userEvent.click(screen.getByRole("button", { name: "Remove" }));
    expect(get()).toMatchObject({ assetId: "", image: "" });
    expect(screen.getByText("No photograph yet. Choose one from the library.")).toBeInTheDocument();
  });

  it("person: name, role and a few words, then the portrait with its description, and no caption", async () => {
    stubApi([]);
    const get = show("person", { heading: "Simran Dhindsa", eyebrow: "Partner", assetId: "a1", image: "https://m.test/a.webp", alt: "Simran" }, { heading: "Add a name." });
    expect(screen.getByLabelText("Name")).toHaveValue("Simran Dhindsa");
    expect(screen.getByLabelText("Role")).toHaveValue("Partner");
    expect(screen.getByLabelText("A few words")).toBeInTheDocument();
    expect(screen.getByLabelText("Description of the photograph")).toHaveValue("Simran");
    expect(screen.queryByLabelText("Caption")).toBeNull();
    expect(screen.getByText("Add a name.")).toBeInTheDocument();
    await userEvent.clear(screen.getByLabelText("Role"));
    await userEvent.type(screen.getByLabelText("Role"), "Founding partner");
    expect(get().eyebrow).toBe("Founding partner");
    await userEvent.click(screen.getByRole("button", { name: "Remove" }));
    expect(get()).toMatchObject({ assetId: "", image: "" });
    expect(screen.getByText("Without a portrait the store shows the initials of the name.")).toBeInTheDocument();
  });
});
