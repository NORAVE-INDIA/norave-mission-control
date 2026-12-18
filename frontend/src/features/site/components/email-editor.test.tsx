import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { error, stubApi, type Route } from "@/test/api-mock";

import { siteSchema, type Site } from "../api/schemas";
import { goTo } from "@/test/next-nav";

import { SiteEditor } from "./site-editor";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
// The Blinking Dot on the design card reads the news feed; these tests count calls to the server, so it stays quiet.
vi.mock("@/features/news/api/hooks", () => ({ useNews: () => ({ data: undefined }), useMarkSeen: () => ({ mutate: vi.fn() }) }));
vi.mock("next/navigation", async () => (await import("@/test/next-nav")).nav);

const KIND = {
  key: "invoice",
  title: "Invoice email",
  when: "Sent when you email an invoice to a customer.",
  default_subject: "Your {brand} invoice {invoice_number}",
  default_body: "Hello {customer_name},\n\nThank you,\n{brand}",
  placeholders: [
    { name: "customer_name", label: "Customer name", required: false },
    { name: "invoice_number", label: "Invoice number", required: false },
    { name: "brand", label: "Brand name", required: false },
  ],
};

function site(over: Record<string, unknown> = {}): Site {
  return siteSchema.parse({ seo: { title: "NORAVE", title_template: "%s | NORAVE", description: "" }, brand: { name: "NORAVE", tagline: "" }, home: { eyebrow: "", headline: "Boots made to last", body: "Hand finished.", cta: null, hero: null }, draft_revision: 3, published_version: 1, readiness: [], email_kinds: [KIND], emails: {}, ...over });
}

function show(s: Site) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <SiteEditor site={s} />
    </QueryClientProvider>,
  );
}

const preview: Route = (url, init) => {
  if (!url.endsWith("/v1/site/emails/preview")) return undefined;
  const sent = JSON.parse(String(init.body)) as { subject: string };
  return [200, { subject: `Rendered ${sent.subject}`, html: "<p>Hello Harpreet Kaur,</p>", text: "Hello Harpreet Kaur," }];
};
const previewCalls = (calls: { url: string; init: RequestInit }[]) => calls.filter((c) => c.url.endsWith("/v1/site/emails/preview"));
const card = () => screen.getByRole("region", { name: "Emails" });
const body = () => within(card()).getByLabelText("Body") as HTMLTextAreaElement;
const subject = () => within(card()).getByLabelText("Subject") as HTMLInputElement;

beforeEach(() => {
  goTo("/site?part=emails");
  granted = ["content.view", "content.edit", "publish.run"];
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("emails card", () => {
  it("shows the default words, what each is for, and a sealed preview of the real email", async () => {
    stubApi([preview]);
    show(site());
    expect(within(card()).getByText("Sent when you email an invoice to a customer.")).toBeInTheDocument();
    expect(within(card()).getByText("Customers get the published wording. Save and publish to change it.")).toBeInTheDocument();
    expect(subject()).toHaveValue(KIND.default_subject);
    expect(body()).toHaveValue(KIND.default_body);
    expect(screen.getByTestId("email-preview-skeleton")).toBeInTheDocument();
    const frame = await screen.findByTitle("Preview of the invoice email");
    expect(frame).toHaveAttribute("sandbox", "");
    expect(frame.getAttribute("sandbox")).not.toMatch(/allow-/);
    expect(frame).toHaveAttribute("referrerpolicy", "no-referrer");
    expect(frame).toHaveAttribute("srcdoc", "<p>Hello Harpreet Kaur,</p>");
    expect(screen.getByTestId("email-subject")).toHaveTextContent(`Rendered ${KIND.default_subject}`);
    expect(within(card()).getByText("Shown with sample details")).toBeInTheDocument();
    expect(within(card()).getByText("Links do not open here.")).toBeInTheDocument();
    expect(within(card()).getByRole("button", { name: "Reset to default" })).toBeDisabled();
  });

  it("fills in a detail where the cursor is, in the box used last", async () => {
    const user = userEvent.setup();
    stubApi([preview]);
    show(site());
    const group = within(card()).getByRole("group", { name: "Fill in details" });
    // Nothing used yet: the body gets it, at the cursor, replacing a selection.
    body().focus();
    body().setSelectionRange(6, 6);
    await user.click(within(group).getByRole("button", { name: "Invoice number" }));
    expect(body()).toHaveValue("Hello {invoice_number}{customer_name},\n\nThank you,\n{brand}");
    // The cursor moves after the inserted detail a frame later; select only once it has, as a person would.
    await waitFor(() => expect(body().selectionStart).toBe(22));
    body().setSelectionRange(6, 22);
    await user.click(within(group).getByRole("button", { name: "Brand name" }));
    expect(body().value.startsWith("Hello {brand}{customer_name},")).toBe(true);
    // Then the subject, once it has been used.
    subject().focus();
    subject().setSelectionRange(0, subject().value.length);
    await user.click(within(group).getByRole("button", { name: "Customer name" }));
    expect(subject()).toHaveValue("{customer_name}");
    for (const b of within(group).getAllByRole("button")) expect(b).toHaveAttribute("type", "button");
  });

  it("goes back to the default after asking first, and only for that email", async () => {
    const user = userEvent.setup();
    stubApi([preview]);
    show(site({ emails: { invoice: { subject: "Receipt {invoice_number}", body: "Own words" } } }));
    expect(body()).toHaveValue("Own words");
    await user.click(within(card()).getByRole("button", { name: "Reset to default" }));
    expect(body()).toHaveValue("Own words"); // not yet
    await user.click(await screen.findByRole("button", { name: "Reset" }));
    expect(body()).toHaveValue(KIND.default_body);
    expect(subject()).toHaveValue(KIND.default_subject);
  });

  it("asks for a preview once after a pause in typing, and keeps the last good one when the words are not good", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const { calls } = stubApi([preview]);
    show(site());
    await screen.findByTitle("Preview of the invoice email");
    expect(previewCalls(calls)).toHaveLength(1);
    for (const text of ["Hi a", "Hi ab", "Hi abc"]) fireEvent.change(subject(), { target: { value: text } });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(250);
    });
    expect(previewCalls(calls)).toHaveLength(1);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300);
    });
    await vi.waitFor(() => expect(previewCalls(calls)).toHaveLength(2));
    expect(JSON.parse(String(previewCalls(calls)[1].init.body))).toEqual({ kind: "invoice", subject: "Hi abc", body: KIND.default_body });
    // A subject that is wrong is shown at once, nothing is sent, and the last preview stays.
    fireEvent.change(subject(), { target: { value: "Order {order_id}" } });
    expect(await screen.findByText(/\{order_id\} is not available in this email/)).toBeInTheDocument();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    expect(previewCalls(calls)).toHaveLength(2);
    expect(screen.getByTitle("Preview of the invoice email")).toBeInTheDocument();
    expect(within(card()).getByText("Fix the marked fields to see the preview update.")).toBeInTheDocument();
  });

  it("keeps the last good preview when the server refuses or asks for a pause", async () => {
    let n = 0;
    stubApi([
      (url, init) => {
        if (!url.endsWith("/v1/site/emails/preview")) return undefined;
        n += 1;
        if (n === 1) return preview(url, init);
        return n === 2 ? error(422, "VALIDATION", "Please check the highlighted fields.") : error(429, "RATE_LIMITED", "Too many previews.");
      },
    ]);
    show(site());
    await screen.findByTitle("Preview of the invoice email");
    fireEvent.change(subject(), { target: { value: "Second" } });
    expect(await within(card()).findByText("Please check the highlighted fields.", {}, { timeout: 3000 })).toBeInTheDocument();
    expect(screen.getByTitle("Preview of the invoice email")).toBeInTheDocument();
    fireEvent.change(subject(), { target: { value: "Third" } });
    expect(await within(card()).findByText("Too many previews in a minute. Keep typing to refresh it.", {}, { timeout: 3000 })).toBeInTheDocument();
    expect(screen.getByTitle("Preview of the invoice email")).toBeInTheDocument();
  });

  it("sends a test with no address in the request and says where it went, masked", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([preview, (url) => (url.endsWith("/v1/site/emails/test") ? [200, { sent_to: "o***@example.com" }] : undefined)]);
    show(site());
    await user.click(within(card()).getByRole("button", { name: "Send me a test" }));
    expect(await within(card()).findByText("Test sent to o***@example.com. It uses sample details.")).toBeInTheDocument();
    const sent = JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/site/emails/test"))?.init.body));
    expect(Object.keys(sent).sort()).toEqual(["body", "kind", "subject"]);
    fireEvent.change(subject(), { target: { value: "A new subject" } });
    expect(within(card()).queryByText("Test sent to o***@example.com. It uses sample details.")).not.toBeInTheDocument();
  });

  it("says plainly when email is not set up or the hourly limit is reached", async () => {
    const user = userEvent.setup();
    let n = 0;
    stubApi([
      preview,
      (url) => {
        if (!url.endsWith("/v1/site/emails/test")) return undefined;
        n += 1;
        return n === 1 ? error(409, "EMAIL_NOT_SET_UP", "Email is not set up yet. Add the Resend key in Integrations.") : error(429, "TOO_MANY_EMAILS", "You have sent 5 test emails in the last hour. Try again later.");
      },
    ]);
    show(site());
    await user.click(within(card()).getByRole("button", { name: "Send me a test" }));
    expect(await within(card()).findByRole("alert")).toHaveTextContent("Email is not set up yet. Add the Resend key in Integrations.");
    await user.click(within(card()).getByRole("button", { name: "Send me a test" }));
    await waitFor(() => expect(within(card()).getByRole("alert")).toHaveTextContent("You have sent 5 test emails in the last hour. Try again later."));
  });

  it("a role that cannot edit can read and preview but not change, fill in, reset or send", async () => {
    granted = ["content.view"];
    stubApi([preview]);
    show(site({ emails: { invoice: { subject: "Own", body: "Own words" } } }));
    expect(subject()).toBeDisabled();
    expect(body()).toBeDisabled();
    for (const b of within(card()).getByRole("group", { name: "Fill in details" }).querySelectorAll("button")) expect(b).toBeDisabled();
    expect(within(card()).getByRole("button", { name: "Reset to default" })).toBeDisabled();
    expect(within(card()).getByRole("button", { name: "Send me a test" })).toBeDisabled();
    expect(await screen.findByTitle("Preview of the invoice email")).toBeInTheDocument();
  });
});

describe("emails and the site save", () => {
  it("saves the emails with the rest, only when they changed", async () => {
    const user = userEvent.setup();
    const saved = site({ emails: { invoice: { subject: KIND.default_subject, body: "Own words" } } });
    const { calls } = stubApi([preview, (url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [200, saved] : undefined)]);
    goTo("/site?part=home");
    show(site());
    // A change to something else sends no emails.
    const headline = screen.getByLabelText("Headline");
    await user.type(headline, "!");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await vi.waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/site/draft"))?.init.body))).not.toHaveProperty("emails");
  });

  it("saves changed words, every kind with its words", async () => {
    const user = userEvent.setup();
    const saved = site({ emails: { invoice: { subject: KIND.default_subject, body: "Own words" } } });
    const { calls } = stubApi([preview, (url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [200, saved] : undefined)]);
    show(site());
    fireEvent.change(body(), { target: { value: "Own words" } });
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await vi.waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(true));
    const sent = JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/site/draft"))?.init.body));
    expect(sent.emails).toEqual({ invoice: { subject: KIND.default_subject, body: "Own words" } });
    expect(await screen.findByText("Draft saved")).toBeInTheDocument();
  });

  it("puts a server refusal under the email field and never on the home body", async () => {
    const user = userEvent.setup();
    stubApi([preview, (url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? error(400, "VALIDATION", "Please check the highlighted fields.", { "emails.invoice.body": "Keep the email shorter, please." }) : undefined)]);
    show(site());
    fireEvent.change(body(), { target: { value: "Own words" } });
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await within(card()).findByText("Keep the email shorter, please.")).toBeInTheDocument();
    expect(body()).toHaveAttribute("aria-invalid", "true");
    expect(body()).toHaveAttribute("data-site-field", "emails.invoice.body");
    expect(screen.getByText("Some fields need a look. They are marked above.")).toBeInTheDocument();
    // The home page's body, a part away, stays clear, and the refusal is still there on coming back.
    act(() => goTo("/site?part=home"));
    expect(await screen.findByLabelText("Body", { selector: "[data-site-field=body]" })).not.toHaveAttribute("aria-invalid");
    act(() => goTo("/site?part=emails"));
    expect(await within(await screen.findByRole("region", { name: "Emails" })).findByText("Keep the email shorter, please.")).toBeInTheDocument();
    // Typing clears it.
    fireEvent.change(body(), { target: { value: "Own words again" } });
    expect(within(card()).queryByText("Keep the email shorter, please.")).not.toBeInTheDocument();
  });

  it("will not save words that fail the checks and says so", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([preview]);
    show(site());
    fireEvent.change(body(), { target: { value: "# Heading" } });
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(within(card()).getByText(/Take out the heading/)).toBeInTheDocument();
    expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(false);
  });

  it("discard brings the saved words back", async () => {
    const user = userEvent.setup();
    stubApi([preview]);
    show(site());
    fireEvent.change(body(), { target: { value: "Changed" } });
    await user.click(screen.getByRole("button", { name: "Discard" }));
    expect(body()).toHaveValue(KIND.default_body);
  });
});
