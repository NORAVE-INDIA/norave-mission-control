import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi, type Reply } from "@/test/api-mock";

import { type Audience, addedText } from "../api/people";
import { CampaignPeople } from "./campaign-people";

afterEach(() => vi.unstubAllGlobals());

const audience: Audience = {
  total: 3, with_email: 2, phone_only: 1, norave_people: 2, can_manage: true,
  groups: [{ source: "file", ref: "r1", label: "Wedding guests.csv", people: 3, with_email: 2, phone_only: 1, norave_people: 2, last_added_at: "2026-12-08T09:00:00Z" }],
};

type Handler = (url: string, init: RequestInit) => Reply | undefined;

function show(handlers: Handler[]) {
  const api = stubApi(handlers);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <CampaignPeople campaignId="c1" />
    </QueryClientProvider>,
  );
  return api;
}

const summary = (a: Audience): Handler => (url) => (url.endsWith("/v1/campaigns/c1/people/summary") ? [200, a] : undefined);

describe("a campaign's people", () => {
  it("shows an editor the counts and why they cannot add anyone", async () => {
    show([summary({ ...audience, can_manage: false })]);
    expect(await screen.findByText("3 people: 2 with an email, 1 with a number only. 2 shop with NORAVÉ.")).toBeInTheDocument();
    expect(screen.getByText("File: Wedding guests.csv")).toBeInTheDocument();
    expect(screen.getByText("Only owners and admins add people and see who they are.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Add from/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Remove/ })).not.toBeInTheDocument();
  });

  it("reads a file first and imports it only when asked", async () => {
    const user = userEvent.setup();
    const { calls } = show([
      summary({ ...audience, total: 0, with_email: 0, phone_only: 0, norave_people: 0, groups: [] }),
      (url) =>
        url.endsWith("/people/file/preview")
          ? [200, { file_name: "guests.csv", rows: 5, found: 3, with_email: 2, phone_only: 1, joined: 1, norave_people: 2, already: 1, new: 2, unread_total: 1, unread: [{ line: 6, text: "no contact here" }] }]
          : undefined,
      (url) => (url.endsWith("/people/file") ? [200, { added: 2, already: 1, audience }] : undefined),
    ]);
    expect(await screen.findByText("Nobody yet.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Add from a file" }));
    await user.upload(screen.getByLabelText("File"), new File(["email\na@x.in\n"], "guests.csv", { type: "text/csv" }));
    await user.click(screen.getByRole("button", { name: "Read the file" }));
    expect(await screen.findByText("2 people new to this campaign.")).toBeInTheDocument();
    expect(screen.getByText("no contact here")).toBeInTheDocument();
    expect(calls.some((c) => c.url.endsWith("/people/file"))).toBe(false);
    await user.click(screen.getByRole("button", { name: "Import 2 people" }));
    expect(await screen.findByText("Added 2 people. 1 was on it already.")).toBeInTheDocument();
    expect(screen.getByText("File: Wedding guests.csv")).toBeInTheDocument();
  });

  it("refuses a file too big before sending it", async () => {
    const user = userEvent.setup();
    const { calls } = show([summary(audience)]);
    await user.click(await screen.findByRole("button", { name: "Add from a file" }));
    await user.upload(screen.getByLabelText("File"), new File(["x".repeat(1024 * 1024)], "big.csv", { type: "text/csv" }));
    expect(screen.getByText("The file is too big. Split it and import the parts.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Read the file" })).toBeDisabled();
    expect(calls.some((c) => c.url.includes("/file"))).toBe(false);
  });

  it("takes a group off after asking", async () => {
    const user = userEvent.setup();
    const { calls } = show([
      summary(audience),
      (url, init) => (init.method === "DELETE" ? [200, { ...audience, total: 0, with_email: 0, phone_only: 0, norave_people: 0, groups: [] }] : undefined),
    ]);
    await user.click(await screen.findByRole("button", { name: "Remove File: Wedding guests.csv" }));
    expect(screen.getByText("3 people leave this campaign. Nobody is removed from our lists or from People.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(screen.getByText("Nobody yet.")).toBeInTheDocument());
    expect(calls.find((c) => c.init.method === "DELETE")?.url).toContain("/v1/campaigns/c1/people?source=file&ref=r1");
  });
});

describe("addedText", () => {
  it.each([
    [{ added: 0, already: 0 }, "Nobody new to add."],
    [{ added: 0, already: 4 }, "Everyone there is on this campaign already."],
    [{ added: 1, already: 0 }, "Added 1 person."],
    [{ added: 1200, already: 3 }, "Added 1,200 people. 3 were on it already."],
  ])("%o reads %s", (r, text) => expect(addedText(r)).toBe(text));
});
