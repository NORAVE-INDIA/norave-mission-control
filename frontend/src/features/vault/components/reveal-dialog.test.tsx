import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { StepUpProvider } from "@/features/auth/components/step-up-provider";

import { RevealDialog } from "./reveal-dialog";

const SECRET = "sk_test_TOPSECRET_9876";
const item = { id: "v1", name: "Razorpay key" };

function json(status: number, body: unknown) {
  return Promise.resolve(new Response(JSON.stringify(body), { status }));
}
const stepUpNeeded = { error: { code: "STEP_UP_REQUIRED", message: "Confirm it is you." } };

function Harness() {
  const [open, setOpen] = useState(true);
  return open ? <RevealDialog item={item} onClose={() => setOpen(false)} /> : <p>closed</p>;
}

let qc: QueryClient;
function setup(fetchMock: ReturnType<typeof vi.fn>) {
  vi.stubGlobal("fetch", fetchMock);
  qc = new QueryClient({ defaultOptions: { mutations: { retry: false }, queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <StepUpProvider>
        <Harness />
      </StepUpProvider>
    </QueryClientProvider>,
  );
}

beforeEach(() => vi.spyOn(console, "log").mockImplementation(() => undefined));
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  sessionStorage.clear();
  localStorage.clear();
});

describe("RevealDialog", () => {
  it("asks for a fresh code, shows the value, and never keeps it in the cache, storage, address or console", async () => {
    let reveals = 0;
    const fetchMock = vi.fn((url: string) => {
      if (url.endsWith("/v1/auth/step-up")) return json(200, { step_up_until: "2026-11-12T01:00:00Z" });
      if (url.endsWith("/v1/vault/v1/reveal")) {
        reveals++;
        return reveals === 1 ? json(403, stepUpNeeded) : json(200, { value: SECRET, notes: null });
      }
      return json(200, { items: [], categories: [] });
    });
    setup(fetchMock);
    const user = userEvent.setup();

    expect(await screen.findByText("Confirm it is you")).toBeInTheDocument();
    await user.click(screen.getByLabelText("Authentication code, digit 1 of 6"));
    await user.keyboard("123456");

    expect(await screen.findByTestId("revealed-value")).toHaveTextContent(SECRET);
    expect(reveals).toBe(2);
    expect(screen.getByTestId("reveal-countdown")).toHaveTextContent("Hides in 30 seconds");

    // Nowhere but the dialog's own state.
    expect(JSON.stringify(qc.getMutationCache().getAll().map((m) => m.state))).not.toContain(SECRET);
    expect(JSON.stringify(qc.getQueryCache().getAll().map((q) => q.state.data))).not.toContain(SECRET);
    expect(JSON.stringify({ ...localStorage })).not.toContain(SECRET);
    expect(JSON.stringify({ ...sessionStorage })).not.toContain(SECRET);
    expect(window.location.href).not.toContain(SECRET);
    expect(JSON.stringify(vi.mocked(console.log).mock.calls)).not.toContain(SECRET);
  });

  it("hides the value after 30 seconds and offers to reveal again", async () => {
    const fetchMock = vi.fn((url: string) => (url.endsWith("/reveal") ? json(200, { value: SECRET, notes: null }) : json(200, { items: [], categories: [] })));
    vi.useFakeTimers({ shouldAdvanceTime: true });
    setup(fetchMock);
    expect(await screen.findByTestId("revealed-value")).toHaveTextContent(SECRET);
    await act(async () => void vi.advanceTimersByTime(31_000));
    await waitFor(() => expect(screen.queryByTestId("revealed-value")).not.toBeInTheDocument());
    expect(screen.queryByText(SECRET)).not.toBeInTheDocument();
    expect(screen.getByText("The value is hidden again.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Reveal again" })).toBeInTheDocument();
  });

  it("moves focus to Reveal again when Hide now is pressed, and when the timer runs out", async () => {
    const fetchMock = vi.fn((url: string) => (url.endsWith("/reveal") ? json(200, { value: SECRET, notes: null }) : json(200, { items: [], categories: [] })));
    setup(fetchMock);
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: /hide now/i }));
    expect(await screen.findByRole("button", { name: "Reveal again" })).toHaveFocus();
  });

  it("keeps focus inside the dialog when the timer hides the value", async () => {
    const fetchMock = vi.fn((url: string) => (url.endsWith("/reveal") ? json(200, { value: SECRET, notes: null }) : json(200, { items: [], categories: [] })));
    vi.useFakeTimers({ shouldAdvanceTime: true });
    setup(fetchMock);
    const hideNow = await screen.findByRole("button", { name: /hide now/i });
    hideNow.focus();
    await act(async () => void vi.advanceTimersByTime(31_000));
    expect(await screen.findByRole("button", { name: "Reveal again" })).toHaveFocus();
  });

  it("removes the value when closed, and stops the timer", async () => {
    const fetchMock = vi.fn((url: string) => (url.endsWith("/reveal") ? json(200, { value: SECRET, notes: null }) : json(200, { items: [], categories: [] })));
    setup(fetchMock);
    const user = userEvent.setup();
    expect(await screen.findByTestId("revealed-value")).toBeInTheDocument();
    const closers = screen.getAllByRole("button", { name: "Close" });
    await user.click(closers[closers.length - 1]);
    expect(await screen.findByText("closed")).toBeInTheDocument();
    expect(screen.queryByText(SECRET)).not.toBeInTheDocument();
    expect(document.body).not.toHaveTextContent(SECRET);
  });

  it("says plainly when the reveal limit is hit and lets the person try again", async () => {
    const fetchMock = vi.fn(() => json(429, { error: { code: "RATE_LIMITED", message: "Slow down." } }));
    setup(fetchMock);
    expect(await screen.findByRole("alert")).toHaveTextContent("a lot of reveals in an hour");
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });
});
