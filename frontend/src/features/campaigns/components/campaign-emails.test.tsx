import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { error, stubApi, type Route } from "@/test/api-mock";

import type { CampaignEmail, CampaignEmails } from "../api/emails";
import { checkDraft } from "./campaign-email-editor";
import { CampaignEmails as Emails, progressText } from "./campaign-emails";
import { logText } from "./email-log-dialog";

afterEach(() => vi.unstubAllGlobals());

const draft: CampaignEmail = {
  id: "e1", subject: "First look", body: "{first_name}, the new hat is here.", button_label: "See it", button_path: "/shop", state: "draft",
  send_at: null, handed_at: null, stopped_at: null, people: 0, sent: 0, waiting: 0, said_no: 0, called_off: 0, cannot: 0, failed: 0, unsubscribed: 0,
  updated_at: "2026-12-08T09:00:00Z", updated_by: "Simran", sent_by: "",
};
const going: CampaignEmail = { ...draft, id: "e2", subject: "Second look", state: "sent", handed_at: "2026-12-08T09:00:00Z", people: 40, sent: 12, waiting: 28, unsubscribed: 1, sent_by: "Simran" };

const data: CampaignEmails = {
  emails: [draft, going],
  defaults: { subject: "Winter Edit", body: "{first_name},\n\nSomething new.", button_label: "See the pieces", button_path: "/shop" },
  reach: 3, left_out: 1, results: { visits: 5, paid_orders: 1 }, daily_share: 60, team_only: true,
  can_edit: true, can_send: true, can_see_log: true,
};

function show(routes: Route[]) {
  const api = stubApi(routes);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <Emails campaignId="c1" />
    </QueryClientProvider>,
  );
  return api;
}

const list = (d: CampaignEmails): Route => (url, init) => (url.endsWith("/v1/campaigns/c1/emails") && (init.method ?? "GET") === "GET" ? [200, d] : undefined);
const preview: Route = (url) => (url.endsWith("/emails/preview") ? [200, { subject: "First look", html: "<p>Hi Meher</p>", text: "Hi Meher" }] : undefined);

describe("a campaign's emails", () => {
  it("shows a viewer the emails and why there are no buttons", async () => {
    show([list({ ...data, can_edit: false, can_send: false, can_see_log: false })]);
    expect(await screen.findByText("Its emails reach 3 people who said yes to offers. 1 person who shops with NORAVÉ is left out: no yes to offers, or no email.")).toBeInTheDocument();
    expect(screen.getByText("Sent to 12 of 40. 28 waiting. 1 unsubscribed.")).toBeInTheDocument();
    expect(screen.getByText("Only owners, admins and editors write campaign emails. Only owners and admins send emails to shoppers.")).toBeInTheDocument();
    for (const name of ["New email", "Edit", "Send", "Stop sending", "See who got it"]) expect(screen.queryByRole("button", { name })).not.toBeInTheDocument();
  });

  it("lets an editor write but not send", async () => {
    show([list({ ...data, can_send: false, can_see_log: false })]);
    expect(await screen.findByRole("button", { name: "Edit" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Send" })).not.toBeInTheDocument();
    expect(screen.getByText("Only owners and admins send emails to shoppers. Only owners and admins see who got it.")).toBeInTheDocument();
  });

  it("starts a new email from the campaign's words and saves it as a draft", async () => {
    const user = userEvent.setup();
    const { calls } = show([list(data), preview, (url, init) => (url.endsWith("/v1/campaigns/c1/emails") && init.method === "POST" ? [201, data] : undefined)]);
    await user.click(await screen.findByRole("button", { name: "New email" }));
    expect(screen.getByLabelText("Subject")).toHaveValue("Winter Edit");
    await user.clear(screen.getByLabelText("Subject"));
    await user.type(screen.getByLabelText("Subject"), "Winter is here");
    await user.click(screen.getByRole("button", { name: "Save email" }));
    await waitFor(() => expect(screen.queryByRole("button", { name: "Save email" })).not.toBeInTheDocument());
    const sent = calls.find((c) => c.init.method === "POST" && c.url.endsWith("/emails"));
    expect(JSON.parse(String(sent?.init.body))).toMatchObject({ subject: "Winter is here", button_path: "/shop" });
  });

  it("shows the server's word on the right field", async () => {
    const user = userEvent.setup();
    show([list(data), preview, (_url, init) => (init.method === "PUT" ? error(422, "VALIDATION", "Check the fields.", { body: "Only {first_name} can be filled in. Remove {city}." }) : undefined)]);
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("button", { name: "Save email" }));
    expect(await screen.findByText("Only {first_name} can be filled in. Remove {city}.")).toBeInTheDocument();
  });

  it("sends at a time only once one is chosen, and stops after asking", async () => {
    const user = userEvent.setup();
    const { calls } = show([
      list(data),
      (url) => (url.endsWith("/e2/stop") ? [200, { ...data, emails: [draft, { ...going, state: "stopped", stopped_at: "2026-12-08T10:00:00Z" }] }] : undefined),
    ]);
    await user.click(await screen.findByRole("button", { name: "Send" }));
    expect(screen.getByText("It goes to 3 people who said yes to offers. The store checks each yes again just before sending.")).toBeInTheDocument();
    await user.click(screen.getByRole("radio", { name: /At a time/ }));
    expect(screen.getByRole("button", { name: "Send later" })).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await user.click(screen.getByRole("button", { name: "Stop sending" }));
    expect(screen.getByText("28 people waiting will not get it. Those it reached already keep it. This cannot be undone.")).toBeInTheDocument();
    await user.click(screen.getAllByRole("button", { name: "Stop sending" }).at(-1)!);
    await waitFor(() => expect(screen.queryByRole("button", { name: "Stop sending" })).not.toBeInTheDocument());
    expect(calls.some((c) => c.url.endsWith("/e2/stop") && c.init.method === "POST")).toBe(true);
  });
});

describe("words", () => {
  it.each([
    [{ status: "sent", reason: "", at: null }, "Sent"],
    [{ status: "skipped", reason: "said_no", at: null }, "Not sent, they said no to offers since"],
    [{ status: "skipped", reason: "called_off", at: null }, "Not sent, the email was stopped"],
    [{ status: "skipped", reason: "cannot_email", at: null }, "Not sent, no email address to send to"],
    [{ status: "failed", reason: "refused", at: null }, "The mail service refused it"],
  ])("%o reads %s", (e, text) => expect(logText(e)).toBe(text));

  it("says nothing of progress for a draft", () => expect(progressText(draft)).toBe(""));

  it("checks the button's two halves together", () => {
    expect(checkDraft({ subject: "a", body: "b", button_label: "Go", button_path: "" })).toHaveProperty("button_path");
    expect(checkDraft({ subject: "a", body: "b", button_label: "", button_path: "/shop" })).toHaveProperty("button_label");
    expect(checkDraft({ subject: "a", body: "b", button_label: "Go", button_path: "//evil.example" })).toHaveProperty("button_path");
    expect(checkDraft({ subject: "a", body: "b", button_label: "", button_path: "" })).toEqual({});
  });
});
