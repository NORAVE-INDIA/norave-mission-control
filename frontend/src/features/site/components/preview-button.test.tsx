import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { PreviewButton } from "./preview-button";

const LINK = "https://store.test/preview?t=abc";
const ok = (url: string, init: RequestInit): [number, unknown] | undefined => (url.endsWith("/v1/site/preview-link") && init.method === "POST" ? [200, { url: LINK, expires_at: "2026-11-14T10:15:00Z" }] : undefined);

type Tab = { closed: boolean; opener: unknown; location: { href: string }; close: () => void; document: { title: string; body: { textContent: string } } };
let tab: Tab;
let open: ReturnType<typeof vi.fn>;

function show(props: Partial<React.ComponentProps<typeof PreviewButton>> = {}) {
  const onProblem = vi.fn();
  const ensureSaved = vi.fn(async () => true);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
      <PreviewButton canEdit dirty={false} ensureSaved={ensureSaved} onProblem={onProblem} {...props} />
    </QueryClientProvider>,
  );
  return { onProblem, ensureSaved };
}

beforeEach(() => {
  tab = { closed: false, opener: {}, location: { href: "" }, close: vi.fn(() => void (tab.closed = true)), document: { title: "", body: { textContent: "" } } };
  open = vi.fn(() => tab);
  vi.stubGlobal("open", open);
});
afterEach(() => vi.unstubAllGlobals());

describe("Preview on the store", () => {
  it("opens the tab at once, then sends it to the link", async () => {
    const { calls } = stubApi([ok]);
    const { onProblem, ensureSaved } = show();
    await userEvent.click(screen.getByRole("button", { name: "Preview on the store" }));
    expect(open).toHaveBeenCalledTimes(1);
    expect(open.mock.calls[0][0]).toBe("");
    await waitFor(() => expect(tab.location.href).toBe(LINK));
    expect(tab.opener).toBeNull();
    expect(ensureSaved).not.toHaveBeenCalled();
    expect(calls).toHaveLength(1);
    expect(onProblem).toHaveBeenLastCalledWith(null);
  });
  it("opens a season look, in a window the size of a phone when asked", async () => {
    stubApi([(url, init) => ok(url.replace("?published=1", ""), init)]);
    show({ look: "new_year", phone: true, label: "New Year, phone" });
    await userEvent.click(screen.getByRole("button", { name: "New Year, phone" }));
    expect(open.mock.calls[0][2]).toBe("popup,width=390,height=844");
    await waitFor(() => expect(tab.location.href).toBe(`${LINK}&look=new_year`));
  });
  it("plays midnight, which the store turns from Christmas to the New Year", async () => {
    stubApi([(url, init) => ok(url.replace("?published=1", ""), init)]);
    show({ look: "midnight", label: "Midnight, computer" });
    await userEvent.click(screen.getByRole("button", { name: "Midnight, computer" }));
    await waitFor(() => expect(tab.location.href).toBe(`${LINK}&look=midnight`));
  });
  it("shows a season look on the published site when no draft waits", async () => {
    const { calls } = stubApi([(url, init) => ok(url.replace("?published=1", ""), init)]);
    show({ hasDraft: false, look: "christmas", label: "Christmas, computer" });
    await userEvent.click(screen.getByRole("button", { name: "Christmas, computer" }));
    await waitFor(() => expect(tab.location.href).toBe(`${LINK}&look=christmas`));
    expect(calls[0].url).toMatch(/preview-link\?published=1$/);
  });
  it("opens again when the first window was closed meanwhile, without saying it was blocked", async () => {
    const second = { opener: {} };
    open.mockImplementationOnce(() => Object.assign(tab, { closed: true })).mockImplementationOnce(() => second);
    stubApi([ok]);
    const { onProblem } = show();
    await userEvent.click(screen.getByRole("button", { name: "Preview on the store" }));
    await waitFor(() => expect(open).toHaveBeenCalledTimes(2));
    expect(open.mock.calls[1][0]).toBe(LINK);
    expect(second.opener).toBeNull();
    expect(onProblem).toHaveBeenLastCalledWith(null);
  });
  it("saves first when there are unsaved changes, and only then asks for the link", async () => {
    const order: string[] = [];
    stubApi([(url, init) => (order.push("link"), ok(url, init))]);
    const { ensureSaved } = show({ dirty: true, ensureSaved: vi.fn(async () => (order.push("save"), true)) });
    await userEvent.click(screen.getByRole("button", { name: "Preview on the store" }));
    await waitFor(() => expect(tab.location.href).toBe(LINK));
    expect(order).toEqual(["save", "link"]);
    void ensureSaved;
  });
  it("closes the tab and asks for no link when the save fails", async () => {
    const { calls } = stubApi([ok]);
    const { onProblem } = show({ dirty: true, ensureSaved: vi.fn(async () => false) });
    await userEvent.click(screen.getByRole("button", { name: "Preview on the store" }));
    await waitFor(() => expect(tab.close).toHaveBeenCalled());
    expect(calls).toHaveLength(0);
    expect(onProblem).not.toHaveBeenCalledWith(expect.stringMatching(/./));
  });
  it.each([
    [409, "NOTHING_TO_PREVIEW", /nothing to preview/i],
    [503, "PREVIEW_NOT_SET_UP", /not set up/i],
    [429, "RATE_LIMITED", /too many/i],
  ])("closes the tab and says it plainly on %i", async (status, code, words) => {
    stubApi([() => error(status, code, "server words")]);
    const { onProblem } = show();
    await userEvent.click(screen.getByRole("button", { name: "Preview on the store" }));
    await waitFor(() => expect(onProblem).toHaveBeenLastCalledWith(expect.stringMatching(words)));
    expect(tab.close).toHaveBeenCalled();
    expect(tab.location.href).toBe("");
  });
  it("is off without permission to edit", () => {
    show({ canEdit: false });
    expect(screen.getByRole("button", { name: "Preview on the store" })).toBeDisabled();
  });
  it("is off while the page is saving", () => {
    show({ disabled: true });
    expect(screen.getByRole("button", { name: "Preview on the store" })).toBeDisabled();
  });
  it("says so when the browser blocks the tab", async () => {
    open.mockReturnValue(null);
    stubApi([ok]);
    const { onProblem } = show();
    await userEvent.click(screen.getByRole("button", { name: "Preview on the store" }));
    await waitFor(() => expect(onProblem).toHaveBeenLastCalledWith(expect.stringMatching(/blocked/i)));
  });
  it("keeps its label and its focus while the link is on its way", async () => {
    let release: (v: [number, unknown]) => void = () => {};
    const { calls } = stubApi([() => new Promise<[number, unknown]>((r) => (release = r))]);
    show();
    const button = screen.getByRole("button", { name: "Preview on the store" });
    await userEvent.click(button);
    await waitFor(() => expect(button).toHaveAttribute("aria-busy", "true"));
    expect(button).toBeEnabled();
    expect(button).toHaveAttribute("aria-disabled", "true");
    await userEvent.click(button);
    expect(open).toHaveBeenCalledTimes(1);
    release([200, { url: LINK, expires_at: "x" }]);
    await waitFor(() => expect(tab.location.href).toBe(LINK));
    expect(calls).toHaveLength(1);
    expect(button).not.toHaveAttribute("aria-busy");
  });
  it("says there is nothing to preview without opening a tab when there is no draft and no changes", async () => {
    const { calls } = stubApi([ok]);
    const { onProblem } = show({ hasDraft: false });
    await userEvent.click(screen.getByRole("button", { name: "Preview on the store" }));
    expect(open).not.toHaveBeenCalled();
    expect(calls).toHaveLength(0);
    expect(onProblem).toHaveBeenLastCalledWith(expect.stringMatching(/nothing to preview/i));
  });
});
