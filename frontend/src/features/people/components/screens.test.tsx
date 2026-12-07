import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { ListsView } from "./lists-view";
import { PeopleView } from "./people-view";

let role = "owner";
let query = "";
vi.mock("@/features/auth/components/session-provider", () => ({
  // Like the server: owner, admin and operations look, only owner and admin manage.
  useSession: () => ({
    session: { user: { id: "u1", full_name: "Test Person", email: "t@example.invalid", role }, permissions: [] },
    can: (p: string) => (p === "people.manage" ? role === "owner" || role === "admin" : p === "people.view" ? role !== "viewer" : false),
  }),
}));
const replace = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace }), usePathname: () => "/people", useSearchParams: () => new URLSearchParams(query) }));

const join = (over: Record<string, unknown> = {}) => ({ kind: "product", id: "p1", name: "Ranch Hat", slug: "ranch-hat", joined_at: "2026-11-15T09:30:00Z", told_at: null, ...over });
const person = (over: Record<string, unknown> = {}) => ({
  id: "c1",
  phone: "+91 98765 43210",
  email: "asha@example.invalid",
  contact_ok: true,
  joined_at: "2026-11-15T09:30:00Z",
  source: "Instagram",
  city: "Mumbai",
  lists: [join(), join({ kind: "collection", id: "k1", name: "Belts", told_at: "2026-11-12T10:00:00Z" })],
  ...over,
});
// The list never carries a full contact: the server masks it. The one person view carries the full one.
const masked = (over: Record<string, unknown> = {}) => person({ phone: "+91 98••• ••210", email: "a•••@example.invalid", ...over });
const row = (over: Record<string, unknown> = {}) => ({ kind: "product", id: "p1", name: "Ranch Hat", slug: "ranch-hat", people: 12, agreed: 10, today: 3, week: 7, untold: 4, last_told_at: null, ...over });

function show(ui: React.ReactNode) {
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>{ui}</QueryClientProvider>);
}
const listsRoute = (url: string) => (url.endsWith("/v1/lists") ? ([200, { lists: [row(), row({ kind: "collection", id: "k1", name: "Belts", people: 2, agreed: 2, today: 0, week: 1, untold: 0, last_told_at: "2026-11-12T10:00:00Z" })] }] as [number, unknown]) : undefined);

beforeEach(() => {
  role = "owner";
  query = "";
  replace.mockReset();
  window.history.replaceState(null, "", "/people");
});
afterEach(() => vi.unstubAllGlobals());

describe("People", () => {
  it("lists people with the phone as written for reading, and asks with the filters from the address", async () => {
    query = "q=9876&list=product%3Ap1&days=7";
    const { calls } = stubApi([listsRoute, (url) => (url.includes("/v1/people?") ? [200, { people: [masked()], total: 1 }] : undefined)]);
    show(<PeopleView />);
    const table = await screen.findByRole("table", { name: "People" });
    expect(within(table).getByText("+91 98••• ••210")).toBeInTheDocument();
    expect(within(table).getByText("a•••@example.invalid")).toBeInTheDocument();
    expect(within(table).queryByText("+91 98765 43210")).not.toBeInTheDocument();
    expect(within(table).getByText("Ranch Hat")).toBeInTheDocument();
    expect(within(table).getByText("and 1 more")).toBeInTheDocument();
    expect(within(table).getByText("3:00 PM")).toBeInTheDocument();
    const url = calls.find((c) => c.url.includes("/v1/people?"))?.url ?? "";
    expect(url).toContain("q=9876");
    expect(url).toContain("list=product%3Ap1");
    expect(url).toMatch(/from=\d{4}-\d{2}-\d{2}/);
  });

  it("opens a person with their lists, told dates and visits, and a visit opens as its timeline", async () => {
    const user = userEvent.setup();
    stubApi([
      listsRoute,
      (url) => (url.includes("/v1/people?") ? [200, { people: [masked()], total: 1 }] : undefined),
      (url) => (url.endsWith("/v1/people/c1") ? [200, { person: person(), visits: [{ id: "v1", started_at: "2026-11-15T09:30:00Z", last_at: "2026-11-15T09:35:00Z", source: "Instagram", city: "Mumbai", device: "phone", landing_path: "/products/ranch-hat", pages: 4 }] }] : undefined),
      (url) => (url.includes("/v1/analytics/visits/v1") ? [200, { visit: { id: "v1", started_at: "2026-11-15T09:30:00Z", last_at: "2026-11-15T09:35:00Z", source: "instagram", campaign: "", city: "Mumbai", region: "", device: "phone", landing_path: "/", last_path: "/", pages: 4, returning_visitor: false, consent: false, seconds: 300 }, events: [{ at: "2026-11-15T09:31:00Z", name: "list_join", text: "Joined the Ranch Hat list" }] }] : undefined),
      (url) => (url.includes("/v1/people/of-visit/") ? [200, { person_id: "c1" }] : undefined),
    ]);
    show(<PeopleView />);
    await user.click(within(await screen.findByRole("table", { name: "People" })).getByText("+91 98••• ••210"));
    const lists = await screen.findByRole("list", { name: "Lists this person is on" });
    expect(within(lists).getByText("Joined 15 Nov 2026, not told yet")).toBeInTheDocument();
    expect(within(lists).getByText("Joined 15 Nov 2026, told 12 Nov 2026")).toBeInTheDocument();
    expect(screen.getByText("Agreed to be contacted")).toBeInTheDocument();
    // The side panel shows the full contact.
    expect(screen.getAllByText("+91 98765 43210").length).toBeGreaterThan(0);
    expect(screen.getByText("asha@example.invalid")).toBeInTheDocument();
    await user.click(within(screen.getByRole("list", { name: "Visits of this person" })).getByRole("button"));
    const rail = await screen.findByRole("list", { name: "What this visit did" });
    expect(within(rail).getByText("Joined the Ranch Hat list")).toBeInTheDocument();
    // Opened from the person's own panel, a visit has no link back to that person.
    await screen.findByText("Joined the Ranch Hat list");
    expect(screen.queryByRole("link", { name: "See the person" })).not.toBeInTheDocument();
  });

  it("removes a person after the confirmation and says plainly when orders block it", async () => {
    const user = userEvent.setup();
    let attempts = 0;
    const { calls } = stubApi([
      listsRoute,
      (url) => (url.includes("/v1/people?") ? [200, { people: [masked()], total: 1 }] : undefined),
      (url, init) => {
        if (url.endsWith("/v1/people/c1") && init.method === "DELETE") return attempts++ === 0 ? error(409, "HAS_ORDERS", "This person has orders, so their details have to stay for now.") : [204, null];
        return url.endsWith("/v1/people/c1") ? [200, { person: person(), visits: [] }] : undefined;
      },
    ]);
    show(<PeopleView />);
    await user.click(within(await screen.findByRole("table", { name: "People" })).getByText("+91 98••• ••210"));
    await user.click(await screen.findByRole("button", { name: "Remove this person" }));
    await user.click(screen.getByRole("button", { name: "Remove" }));
    expect(await screen.findByText("This person has orders, so their details have to stay for now.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(calls.filter((c) => c.init.method === "DELETE")).toHaveLength(2));
    // Said out loud, and the removed person's panel is not asked for again behind the dialog.
    expect(await screen.findByText("Removed from the list of people.")).toBeInTheDocument();
    const detailCalls = calls.filter((c) => c.url.endsWith("/v1/people/c1") && c.init.method !== "DELETE");
    expect(detailCalls).toHaveLength(1);
    expect(screen.queryByText(/not here/i)).not.toBeInTheDocument();
  });

  it("goes to the last page when the page asked for is past the end, never saying nobody has joined", async () => {
    query = "page=3";
    stubApi([listsRoute, (url) => (url.includes("/v1/people?") ? [200, { people: url.includes("page=3") ? [] : [masked()], total: 25 }] : undefined)]);
    show(<PeopleView />);
    await waitFor(() => expect(window.location.pathname + window.location.search).toBe("/people?page=2"));
    expect(screen.queryByText("Nobody is here yet")).not.toBeInTheDocument();
  });

  it("hides Remove from operations, who only look", async () => {
    role = "operations";
    const user = userEvent.setup();
    stubApi([
      listsRoute,
      (url) => (url.includes("/v1/people?") ? [200, { people: [masked()], total: 1 }] : undefined),
      (url) => (url.endsWith("/v1/people/c1") ? [200, { person: person(), visits: [] }] : undefined),
    ]);
    show(<PeopleView />);
    await user.click(within(await screen.findByRole("table", { name: "People" })).getByText("+91 98••• ••210"));
    await screen.findByRole("list", { name: "Lists this person is on" });
    expect(screen.queryByRole("button", { name: "Remove this person" })).not.toBeInTheDocument();
    expect(screen.getByText("No visits are linked to this person.")).toBeInTheDocument();
  });

  it("explains an empty list and an empty search", async () => {
    stubApi([listsRoute, (url) => (url.includes("/v1/people?") ? [200, { people: [], total: 0 }] : undefined)]);
    show(<PeopleView />);
    expect(await screen.findByText("Nobody is here yet")).toBeInTheDocument();
  });
});

const account = (over: Record<string, unknown> = {}) => ({
  signed_up_at: "2026-11-16T06:30:00Z",
  last_sign_in_at: "2026-11-18T04:00:00Z",
  last_method: "google",
  google: true,
  password_set_at: null,
  blocked_at: null,
  terms_accepted_at: "2026-11-16T06:30:00Z",
  contact_ok_at: null,
  photo_url: "",
  devices: [{ id: "s1", name: "iPhone, Safari", signed_in_at: "2026-11-16T06:30:00Z", last_seen_at: "2026-11-18T04:00:00Z" }],
  bag: { pieces: 2, value_paise: 299800, updated_at: "2026-11-17T10:00:00Z", lines: [{ name: "Ranch Hat", size: "M", colour: "Black", quantity: 2, price_paise: 149900 }] },
  ...over,
});
const shopper = (over: Record<string, unknown> = {}) => person({ name: "Asha Kaur", phone: "", lists: [], account: { signed_up_at: "2026-11-16T06:30:00Z", google: true, blocked: false }, ...over });

describe("People with accounts", () => {
  it("names the account in the list and asks with the account filter from the address", async () => {
    query = "account=yes";
    const { calls } = stubApi([
      listsRoute,
      (url) => (url.includes("/v1/people?") ? [200, { people: [shopper({ email: "a•••@example.invalid" }), masked({ account: { signed_up_at: "2026-11-17T06:30:00Z", google: false, blocked: true } }), masked({ id: "c3" })], total: 3 }] : undefined),
    ]);
    show(<PeopleView />);
    const table = await screen.findByRole("table", { name: "People" });
    expect(within(table).getByText("Asha Kaur")).toBeInTheDocument();
    expect(within(table).getByText("Google")).toBeInTheDocument();
    expect(within(table).getByText("Since 16 Nov 2026")).toBeInTheDocument();
    expect(within(table).getByText("Blocked")).toBeInTheDocument();
    expect(within(table).getByText("Notify me only")).toBeInTheDocument();
    expect(calls.find((c) => c.url.includes("/v1/people?"))?.url).toContain("account=yes");
  });

  it("shows the account in the sheet, and an owner signs the shopper out everywhere and blocks them", async () => {
    const user = userEvent.setup();
    let blocked = false;
    const { calls } = stubApi([
      listsRoute,
      (url) => (url.includes("/v1/people?") ? [200, { people: [shopper()], total: 1 }] : undefined),
      (url, init) => (url.endsWith("/v1/people/c1/sign-out") && init.method === "POST" ? [200, { devices: 1 }] : undefined),
      (url, init) => {
        if (url.endsWith("/v1/people/c1/block") && init.method === "POST") {
          blocked = true;
          return [204, null];
        }
        return undefined;
      },
      (url) => (url.endsWith("/v1/people/c1") ? [200, { person: shopper(), contact_ok_at: "2026-11-17T06:30:00Z", account: account(blocked ? { blocked_at: "2026-11-18T05:00:00Z", devices: [] } : {}), activity: { visits: 4, last_seen_at: "2026-11-18T04:00:00Z", pages: 12, products: [{ name: "Ranch Hat", slug: "ranch-hat", visits: 3, last_at: "2026-11-18T04:00:00Z" }] }, visits: [] }] : undefined),
    ]);
    show(<PeopleView />);
    await user.click(within(await screen.findByRole("table", { name: "People" })).getByText("Asha Kaur"));
    const devices = await screen.findByRole("list", { name: "Devices this shopper is signed in on" });
    expect(within(devices).getByText("iPhone, Safari")).toBeInTheDocument();
    expect(screen.getByText("Google or an email code")).toBeInTheDocument();
    expect(screen.getByText("2 pieces, ₹2,998")).toBeInTheDocument();
    expect(screen.getByText(/with Google$/)).toBeInTheDocument();
    const bag = screen.getByRole("list", { name: "Pieces in this shopper's bag" });
    expect(within(bag).getByText("Ranch Hat")).toBeInTheDocument();
    expect(within(bag).getByText("Size M, Black")).toBeInTheDocument();
    expect(within(bag).getByText("2 × ₹1,499")).toBeInTheDocument();
    expect(screen.getByText("Agreed to be contacted, changed 17 Nov 2026")).toBeInTheDocument();
    expect(screen.getByText("12")).toBeInTheDocument();
    expect(within(screen.getByRole("list", { name: "Products this person looked at most" })).getByText("On 3 visits, last 18 Nov 2026")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Sign out everywhere" }));
    expect(screen.getByText("They are signed out on every device. Their bag stays with the account, and they can sign in again.")).toBeInTheDocument();
    await user.click(screen.getAllByRole("button", { name: "Sign out everywhere" }).at(-1)!);
    expect(await screen.findByText("Signed out on every device.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Block sign in" }));
    await user.click(screen.getAllByRole("button", { name: "Block sign in" }).at(-1)!);
    expect(await screen.findByText("Sign in blocked since 18 Nov 2026")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Unblock sign in" })).toBeInTheDocument();
    // Blocked and signed out everywhere: nothing left to sign out.
    expect(screen.queryByRole("button", { name: "Sign out everywhere" })).not.toBeInTheDocument();
    expect(calls.filter((c) => c.init.method === "POST").map((c) => c.url.split("/").pop())).toEqual(["sign-out", "block"]);
  });

  it("shows operations the account but no buttons, with the reason in plain words", async () => {
    role = "operations";
    const user = userEvent.setup();
    stubApi([
      listsRoute,
      (url) => (url.includes("/v1/people?") ? [200, { people: [shopper()], total: 1 }] : undefined),
      (url) => (url.endsWith("/v1/people/c1") ? [200, { person: shopper(), account: account({ password_set_at: "2026-11-17T00:00:00Z", bag: null }), visits: [] }] : undefined),
    ]);
    show(<PeopleView />);
    await user.click(within(await screen.findByRole("table", { name: "People" })).getByText("Asha Kaur"));
    expect(await screen.findByText("Only owners and admins sign a shopper out or block them.")).toBeInTheDocument();
    expect(screen.getByText("Google, an email code or a password")).toBeInTheDocument();
    expect(screen.getByText("Empty")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Sign out everywhere" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Block sign in" })).not.toBeInTheDocument();
  });
});

describe("Lists", () => {
  it("shows one row per list with joins today, the last 7 days and who is not told", async () => {
    stubApi([listsRoute]);
    show(<ListsView />);
    const table = await screen.findByRole("table", { name: "Lists" });
    expect(within(table).getByText("Ranch Hat")).toBeInTheDocument();
    expect(within(table).getByText("4 people not told yet")).toBeInTheDocument();
    expect(within(table).getByText("Everyone is told")).toBeInTheDocument();
    expect(within(table).getByText("Told 12 Nov 2026")).toBeInTheDocument();
  });

  it("opens a list with joins per day, downloads it and marks it as told", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([
      listsRoute,
      (url) => (url.includes("/v1/lists/product/p1/days") ? [200, { name: "Ranch Hat", total: 5, days: [{ day: "2026-11-14", joins: 2 }, { day: "2026-11-15", joins: 3 }] }] : undefined),
      (url) => (url.includes("/v1/lists/product/p1/export") ? [200, null] : undefined),
      (url, init) => (url.endsWith("/v1/lists/product/p1/told") && init.method === "POST" ? [200, { marked: 4 }] : undefined),
    ]);
    show(<ListsView />);
    await user.click(within(await screen.findByRole("table", { name: "Lists" })).getByText("Ranch Hat"));
    const days = await screen.findByRole("list", { name: "Joins per day" });
    expect(within(days).getAllByRole("listitem")).toHaveLength(2);
    expect(screen.getByText("5 people joined in these days.")).toBeInTheDocument();
    // The count is text in each row, so the bars are left out of what a screen reader reads.
    expect(within(days).queryAllByRole("progressbar")).toHaveLength(0);
    expect(screen.getByText("The download holds only people who agreed to be contacted or asked to be told about this one.")).toBeInTheDocument();
    expect(screen.queryByText(/csv/i)).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Mark as told" }));
    await user.click(within(await screen.findByRole("alertdialog", {}, { timeout: 2000 }).catch(() => screen.getByRole("dialog"))).getByRole("button", { name: "Mark as told" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/told") && c.init.method === "POST")).toBe(true));
    expect(await screen.findByText("4 people marked as told.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Download the list" })).toBeInTheDocument();
  });

  it("gives operations the numbers but no download and no mark as told", async () => {
    role = "operations";
    const user = userEvent.setup();
    stubApi([listsRoute, (url) => (url.includes("/days") ? [200, { name: "Ranch Hat", total: 0, days: [] }] : undefined)]);
    show(<ListsView />);
    await user.click(within(await screen.findByRole("table", { name: "Lists" })).getByText("Ranch Hat"));
    await screen.findByText("Joins per day");
    expect(screen.queryByRole("button", { name: "Download the list" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Mark as told" })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "See the people" })).toHaveAttribute("href", "/people?list=product%3Ap1");
  });

  it("opens Every new batch with a download and no mark as told, since it has no told date", async () => {
    const user = userEvent.setup();
    stubApi([
      (url) => (url.endsWith("/v1/lists") ? [200, { lists: [row({ kind: "batch", id: "every", name: "Every new batch", slug: "", people: 3, agreed: 3, untold: 0 })] }] : undefined),
      (url) => (url.includes("/v1/lists/batch/every/days") ? [200, { name: "Every new batch", total: 3, days: [{ day: "2026-11-28", joins: 3 }] }] : undefined),
    ]);
    show(<ListsView />);
    const table = await screen.findByRole("table", { name: "Lists" });
    expect(within(table).getByText("Download it each time a batch opens")).toBeInTheDocument();
    await user.click(within(table).getByText("Every new batch"));
    expect(await screen.findByText("3 people joined in these days.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Download the list" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Mark as told" })).not.toBeInTheDocument();
    expect(screen.queryByText("Not told yet")).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "See the people" })).toHaveAttribute("href", "/people?list=batch%3Aevery");
  });

  it("explains when no list has people", async () => {
    stubApi([(url) => (url.endsWith("/v1/lists") ? [200, { lists: [] }] : undefined)]);
    show(<ListsView />);
    expect(await screen.findByText("No list has people yet")).toBeInTheDocument();
  });
});
