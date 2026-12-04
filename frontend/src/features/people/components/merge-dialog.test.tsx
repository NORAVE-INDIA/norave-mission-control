import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { personSchema } from "../api/schemas";
import { MergeDialog, mergedText } from "./merge-dialog";

afterEach(() => vi.unstubAllGlobals());

const guest = personSchema.parse({ id: "g1", phone: "+91 98••• ••210", joined_at: "2026-12-01T00:00:00Z" });
const account = { id: "a1", name: "Simran K", email: "si••••@gmail.com", account: { signed_up_at: "2026-12-02T00:00:00Z", google: true, blocked: false }, joined_at: "2026-12-02T00:00:00Z" };

function show(mergeReply: [number, unknown], onMerged = vi.fn()) {
  const api = stubApi([
    // The list answers only the page sizes the People list allows (10, 20, 50, 100), like the server.
    (url, init) =>
      url.includes("/v1/people?") && (!init.method || init.method === "GET")
        ? ["10", "20", "50", "100"].includes(new URL(url, "http://x").searchParams.get("size") ?? "")
          ? [200, { people: [account, { ...guest }], total: 2 }]
          : [400, { error: { code: "VALIDATION", message: "Please check the filters." } }]
        : undefined,
    (url, init) => (url.endsWith("/v1/people/g1/merge") && init.method === "POST" ? mergeReply : undefined),
  ]);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <MergeDialog person={guest} open onOpenChange={() => {}} onMerged={onMerged} />
    </QueryClientProvider>,
  );
  return { ...api, onMerged };
}

describe("merge into an account", () => {
  it("finds the account, never offers the record itself, and merges into the picked one", async () => {
    const user = userEvent.setup();
    const done = { into: "a1", lists_moved: 1, lists_joined: 1, visitors: 2, choices: 1, phone_moved: true };
    const { calls, onMerged } = show([200, done]);
    expect(screen.getByRole("button", { name: "Merge" })).toBeDisabled();
    await user.type(screen.getByLabelText("Find the account"), "simran");
    const option = await screen.findByRole("radio", { name: /Simran K/ });
    expect(screen.getAllByRole("radio")).toHaveLength(1);
    await user.click(option);
    expect(option).toHaveAttribute("aria-checked", "true");
    await user.dblClick(screen.getByRole("button", { name: "Merge" }));
    await waitFor(() => expect(onMerged).toHaveBeenCalledWith("a1", done));
    expect(calls.filter((c) => c.init.method === "POST")).toHaveLength(1);
    const post = calls.find((c) => c.init.method === "POST");
    expect(JSON.parse(String(post?.init.body))).toEqual({ into: "a1" });
  });

  it("shows the refusal in words and keeps the dialog open", async () => {
    const user = userEvent.setup();
    show([409, { error: { code: "HAS_ORDERS", message: "This person has orders, so their record has to stay." } }]);
    await user.type(screen.getByLabelText("Find the account"), "simran");
    await user.click(await screen.findByRole("radio", { name: /Simran K/ }));
    await user.click(screen.getByRole("button", { name: "Merge" }));
    expect(await screen.findByText("This person has orders, so their record has to stay.")).toBeInTheDocument();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });

  it("says what moved", () => {
    expect(mergedText({ into: "a", lists_moved: 1, lists_joined: 0, visitors: 1, choices: 2, phone_moved: true })).toBe(
      "Merged. 1 list, 2 choices, 1 visit link moved to the account, with the number.",
    );
  });
});
