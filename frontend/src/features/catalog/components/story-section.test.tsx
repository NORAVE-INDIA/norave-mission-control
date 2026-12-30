import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { product } from "../test/fixtures";
import { StorySection } from "./story-section";

afterEach(() => vi.unstubAllGlobals());

function show(disabled = false, over: Record<string, unknown> = {}) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <StorySection product={product({ version: 4, ...over })} disabled={disabled} />
    </QueryClientProvider>,
  );
}

describe("StorySection", () => {
  it("adds a detail and a question and saves both with the product's version", async () => {
    const user = userEvent.setup();
    const saved = { details: [{ label: "Material", value: "Wool felt" }], questions: [{ question: "Does it run small?", answer: "Order your usual size." }] };
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/products/p1") && init.method === "PATCH" ? [200, { ...product({ version: 5 }), ...saved }] : undefined)]);
    show();
    await user.click(screen.getByRole("button", { name: "Add a detail" }));
    await user.type(screen.getByLabelText("Detail 1 name"), "Material");
    await user.type(screen.getByLabelText("Detail 1"), "Wool felt");
    await user.click(screen.getByRole("button", { name: "Add a question" }));
    await user.type(screen.getByLabelText("Question 1"), "Does it run small?");
    await user.type(screen.getByLabelText("Answer 1"), "Order your usual size.");
    await user.click(screen.getByRole("button", { name: "Save details and questions" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "PATCH")).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.init.method === "PATCH")?.init.body))).toEqual({ version: 4, ...saved });
    expect(await screen.findByText("Saved. It shows on the store once the product is published.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save details and questions" })).toBeDisabled();
  });

  it("puts the server's refusal on the line it is about, and Discard brings the saved lists back", async () => {
    const user = userEvent.setup();
    stubApi([(_, init) => (init.method === "PATCH" ? [400, { error: { code: "VALIDATION", message: "Please check the highlighted fields.", fields: { "details.0.value": "Fill in the detail, or remove the line." } } }] : undefined)]);
    show(false, { details: [{ label: "Sole", value: "Leather" }] });
    await user.clear(screen.getByLabelText("Detail 1"));
    await user.click(screen.getByRole("button", { name: "Save details and questions" }));
    expect(await screen.findByText("Fill in the detail, or remove the line.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Discard" }));
    expect(screen.getByLabelText("Detail 1")).toHaveValue("Leather");
  });

  it("moves a detail up with its words, saves the new order, and takes out the row that was tapped", async () => {
    const user = userEvent.setup();
    const [care, sole, leather] = [{ label: "Care", value: "Wipe dry" }, { label: "Sole", value: "Rubber" }, { label: "Leather", value: "Suede" }];
    const { calls } = stubApi([(_, init) => (init.method === "PATCH" ? [200, { ...product({ version: 5 }), details: [leather, sole] }] : undefined)]);
    show(false, { details: [care, sole, leather] });
    await user.click(screen.getByRole("button", { name: "Move Leather up" }));
    await user.click(screen.getByRole("button", { name: "Move Leather up" }));
    expect(screen.getByLabelText("Detail 1")).toHaveValue("Suede");
    await user.click(screen.getByRole("button", { name: "Remove detail 2" }));
    await user.click(screen.getByRole("button", { name: "Save details and questions" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "PATCH")).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.init.method === "PATCH")?.init.body)).details).toEqual([leather, sole]);
  });

  it("shows the lists without a save for someone who may not edit", () => {
    show(true, { questions: [{ question: "Is it waterproof?", answer: "Not fully." }] });
    expect(screen.getByLabelText("Question 1")).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Save details and questions" })).toBeNull();
  });
});
