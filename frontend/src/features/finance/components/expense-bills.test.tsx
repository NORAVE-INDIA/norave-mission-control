import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import type { ExpenseBill, WaitingBill } from "../api/expenses";
import { ExpenseBills } from "./expense-bills";

vi.mock("@/features/media/lib/put-file", () => ({ putFile: () => Promise.resolve() }));

const savedBill: ExpenseBill = { id: "b1", file_name: "Hosting bill.png", kind: "photo", added_by_name: "Akash", added_at: "2026-12-05T10:00:00Z" };

function Harness({ editable = true, saved = [savedBill], onOpenOther = () => {} }: { editable?: boolean; saved?: ExpenseBill[]; onOpenOther?: (id: string) => void }) {
  const [added, setAdded] = useState<WaitingBill[]>([]);
  const [removed, setRemoved] = useState<string[]>([]);
  return (
    <>
      <ExpenseBills
        expenseId="e1"
        saved={saved}
        added={added}
        removed={removed}
        onAdd={(b) => setAdded((a) => [...a, b])}
        onDropAdded={(id) => setAdded((a) => a.filter((b) => b.id !== id))}
        onToggleRemove={(id) => setRemoved((r) => (r.includes(id) ? r.filter((x) => x !== id) : [...r, id]))}
        onOpenOther={onOpenOther}
        onBusy={() => {}}
        editable={editable}
        disabled={false}
      />
      <output data-testid="state">{JSON.stringify({ added: added.map((b) => b.id), removed })}</output>
    </>
  );
}

function show(props: Parameters<typeof Harness>[0] = {}) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
      <Harness {...props} />
    </QueryClientProvider>,
  );
}

const ticket = { id: "a".repeat(32), upload_url: "https://r2.test/put", headers: {}, expires_at: "2026-12-05T11:00:00Z" };

afterEach(() => vi.unstubAllGlobals());

// Phase 9c: bills are added before the save, taken off with a way back, and the same file twice is pointed out.
describe("ExpenseBills", () => {
  it("adds a bill, says when the same file is on another expense, and opens that one", async () => {
    const user = userEvent.setup();
    const opened = vi.fn();
    stubApi([
      (url, init) => (url.endsWith("/v1/expenses/bills") && init.method === "POST" ? [201, ticket] : undefined),
      (url) =>
        url.includes("/confirm")
          ? [200, { id: "w1", file_name: "copy.png", kind: "photo", added_by_name: "Akash", added_at: null, same_as: { expense_id: "e9", vendor_name: "Amazon Web Services" } }]
          : undefined,
    ]);
    show({ onOpenOther: opened });
    await user.upload(document.querySelector('input[type="file"]') as HTMLInputElement, new File(["x"], "copy.png", { type: "image/png" }));
    expect(await screen.findByText("copy.png")).toBeInTheDocument();
    expect(screen.getByText("This file is already on the expense for Amazon Web Services.")).toBeInTheDocument();
    expect(screen.getByTestId("state").textContent).toContain('"added":["w1"]');
    await user.click(screen.getByRole("button", { name: "Open that expense" }));
    expect(opened).toHaveBeenCalledWith("e9");
  });

  it("says why a file is refused, by its name", async () => {
    const user = userEvent.setup();
    stubApi([() => error(415, "UNSUPPORTED_TYPE", "iPhone HEIC photos cannot be read here. Please send it as a JPEG or PDF.")]);
    show();
    await user.upload(document.querySelector('input[type="file"]') as HTMLInputElement, new File(["x"], "IMG_0001.png", { type: "image/png" }));
    expect(await screen.findByText("IMG_0001.png: iPhone HEIC photos cannot be read here. Please send it as a JPEG or PDF.")).toBeInTheDocument();
  });

  it("takes a saved bill off when saved, with a way to keep it, and opens it in a new tab", async () => {
    const user = userEvent.setup();
    stubApi([]);
    show();
    expect(screen.getByRole("link", { name: "Open Hosting bill.png" })).toHaveAttribute("target", "_blank");
    await user.click(screen.getByRole("button", { name: "Take off Hosting bill.png" }));
    expect(screen.getByText("Taken off when saved. It stays in the books.")).toBeInTheDocument();
    expect(screen.getByTestId("state").textContent).toContain('"removed":["b1"]');
    await user.click(screen.getByRole("button", { name: "Keep Hosting bill.png" }));
    expect(screen.getByTestId("state").textContent).toContain('"removed":[]');
  });

  it("says how many more fit when too many are chosen, and adds only those", async () => {
    const user = userEvent.setup();
    let n = 0;
    stubApi([
      (url, init) => (url.endsWith("/v1/expenses/bills") && init.method === "POST" ? [201, ticket] : undefined),
      (url) => (url.includes("/confirm") ? [200, { id: `w${++n}`, file_name: `bill${n}.png`, kind: "photo", added_by_name: "Akash", added_at: null }] : undefined),
    ]);
    // Nine saved bills leave room for one.
    show({ saved: Array.from({ length: 9 }, (_, i) => ({ ...savedBill, id: `s${i}`, file_name: `old${i}.png` })) });
    const files = [1, 2, 3].map((i) => new File(["x"], `new${i}.png`, { type: "image/png" }));
    await user.upload(document.querySelector('input[type="file"]') as HTMLInputElement, files);
    expect(await screen.findByText("Only 1 more bill fits on this expense, so only the first was added.")).toBeInTheDocument();
    expect(await screen.findByText("bill1.png")).toBeInTheDocument();
    expect(screen.getByTestId("state").textContent).toContain('"added":["w1"]');
  });

  it("lets someone who may not change the expense only open its bills", () => {
    stubApi([]);
    show({ editable: false });
    expect(screen.getByRole("link", { name: "Open Hosting bill.png" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Add a bill" })).toBeNull();
    expect(screen.queryByRole("button", { name: /Take off/ })).toBeNull();
  });
});
