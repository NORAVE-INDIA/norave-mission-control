import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FormProvider, useForm } from "react-hook-form";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { product, sessionFor } from "../test/fixtures";
import { toFormValues } from "../lib/product-form";
import { SeoAiButton, useSeoAi } from "./seo-ai";
import { SeoSection } from "./seo-section";

vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor("catalog.view", "catalog.manage") }));
afterEach(() => vi.unstubAllGlobals());

function Form({ seo }: { seo: { title: string; description: string } }) {
  const form = useForm({ defaultValues: { ...toFormValues(product()), seo_title: seo.title, seo_description: seo.description } });
  return (
    <FormProvider {...form}>
      <SeoSection productId="p1" disabled={false} />
    </FormProvider>
  );
}

function show(ready: boolean, seo = { title: "", description: "" }) {
  const draft = { title: "Ranch Felt Cowboy Hat, wool felt", description: "A wide brim hat, shaped by hand.", problems: [] };
  const api = stubApi([
    (url) => (url.endsWith("/v1/ai") ? [200, { ready }] : undefined),
    (url, init) => (url.endsWith("/v1/products/p1/seo-draft") && init.method === "POST" ? [200, draft] : undefined),
  ]);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <Form seo={seo} />
    </QueryClientProvider>,
  );
  return api;
}

describe("the AI button in SEO", () => {
  it("writes at once when both boxes are empty, and Undo puts the empty boxes back", async () => {
    const user = userEvent.setup();
    const { calls } = show(true);
    await user.click(await screen.findByRole("button", { name: "Write with AI" }));
    await waitFor(() => expect(screen.getByLabelText(/SEO title/)).toHaveValue("Ranch Felt Cowboy Hat, wool felt"));
    expect(JSON.parse(String(calls.find((c) => c.url.endsWith("/seo-draft"))?.init.body))).toEqual({ action: "write", title: "", description: "" });
    expect(screen.queryByRole("menu")).toBeNull();
    expect(screen.getByText("A suggestion. Save keeps it.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Undo" }));
    expect(screen.getByLabelText(/SEO title/)).toHaveValue("");
  });

  it("offers the menu when there is text, and sends the chosen action", async () => {
    const user = userEvent.setup();
    const { calls } = show(true, { title: "Old title", description: "Old words" });
    await user.click(await screen.findByRole("button", { name: "Write with AI" }));
    await user.click(await screen.findByRole("menuitem", { name: "Shorter" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/seo-draft"))).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.url.endsWith("/seo-draft"))?.init.body))).toEqual({ action: "shorter", title: "Old title", description: "Old words" });
  });

  it("stays hidden while no Groq key is saved", async () => {
    show(false);
    await waitFor(() => expect(screen.getByLabelText(/SEO title/)).toBeInTheDocument());
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByRole("button", { name: "Write with AI" })).toBeNull();
  });

  it("drafts a collection's SEO through boxes the page hands in", async () => {
    const user = userEvent.setup();
    const boxes = { seo_title: "", seo_description: "" };
    function Collection() {
      const ai = useSeoAi({ kind: "collections", id: "c1" }, false, { get: (b) => boxes[b], set: (b, v) => (boxes[b] = v) });
      return <SeoAiButton ai={ai} />;
    }
    const { calls } = stubApi([
      (url) => (url.endsWith("/v1/ai") ? [200, { ready: true }] : undefined),
      (url) => (url.endsWith("/v1/collections/c1/seo-draft") ? [200, { title: "Felt Hats", description: "Hats in wool felt, shaped by hand.", problems: [] }] : undefined),
    ]);
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
        <Collection />
      </QueryClientProvider>,
    );
    await user.click(await screen.findByRole("button", { name: "Write with AI" }));
    await waitFor(() => expect(boxes.seo_title).toBe("Felt Hats"));
    expect(calls.some((c) => c.url.endsWith("/v1/collections/c1/seo-draft"))).toBe(true);
  });
});
