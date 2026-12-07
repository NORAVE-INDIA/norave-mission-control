import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, renderHook, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { stubApi } from "@/test/api-mock";

import { ApproveFlow, useApprovalKey } from "./approve-flow";

afterEach(() => {
  sessionStorage.clear();
  window.history.replaceState(null, "", "/");
  vi.unstubAllGlobals();
});

describe("useApprovalKey", () => {
  it("reads the key after #, keeps it for this tab and takes it out of the address", () => {
    window.history.replaceState(null, "", "/approve#key-one");
    const { result } = renderHook(() => useApprovalKey());
    expect(result.current).toBe("key-one");
    expect(sessionStorage.getItem("norave-approval")).toBe("key-one");
    expect(window.location.href).not.toContain("key-one");
    expect(window.location.pathname).toBe("/approve");
  });

  it("finds the kept key again after sign in, and a new link wins over it", () => {
    sessionStorage.setItem("norave-approval", "key-one");
    window.history.replaceState(null, "", "/approve");
    expect(renderHook(() => useApprovalKey()).result.current).toBe("key-one");
    window.history.replaceState(null, "", "/approve#key-two");
    expect(renderHook(() => useApprovalKey()).result.current).toBe("key-two");
    expect(sessionStorage.getItem("norave-approval")).toBe("key-two");
  });

  it("is empty when the page was opened without the app's link", () => {
    window.history.replaceState(null, "", "/approve");
    expect(renderHook(() => useApprovalKey()).result.current).toBe("");
  });
});

describe("ApproveFlow", () => {
  it("keeps the answer on screen after approving, when the page reads the step again", async () => {
    const step = { action: "Change a barcode (Staging)", app: "Claude", asked_at: "2026-12-07T10:00:00Z", expires_at: "2026-12-07T10:05:00Z", environment: "Staging", two_factor_on: true };
    let state = "waiting";
    stubApi([
      (u) => (u.includes("/v1/auth/session") ? [200, sessionFor().session] : undefined),
      (u) => (u.includes("/v1/auth/step-up") ? [200, { step_up_until: "2026-12-07T10:10:00Z" }] : undefined),
      (u) => (u.includes("/v1/mcp/approvals/check") ? [200, { ...step, state }] : undefined),
      (u) => (u.includes("/v1/mcp/approvals/approve") ? [200, { app: "Claude", approved: true }] : undefined),
    ]);
    window.history.replaceState(null, "", "/approve#key-one");
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <ApproveFlow />
      </QueryClientProvider>,
    );
    fireEvent.change(await screen.findByLabelText("Your code to approve, digit 1 of 6"), { target: { value: "123456" } });
    expect(await screen.findByText(/^Approved\. Go back to Claude/)).toBeInTheDocument();
    // The app makes the change; the page reads the step again and must still know which step it shows.
    state = "done";
    await act(() => qc.invalidateQueries());
    // Query results reach the page on the next tick.
    await act(() => new Promise((r) => setTimeout(r, 0)));
    expect(screen.getByText(/^Approved\. Go back to Claude/)).toBeInTheDocument();
    expect(screen.queryByText("This page needs the app's link")).toBeNull();
  });
});
