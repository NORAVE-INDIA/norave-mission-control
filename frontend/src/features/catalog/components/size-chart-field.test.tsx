import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import type { SizeChart } from "../api/size-charts";
import { SizeChartField } from "./size-chart-field";

afterEach(() => vi.unstubAllGlobals());

const chart = (id: string, name: string, rows: number, columns = ["Belt size", "Waist (in)", "Waist (cm)", "Hip (cm)"]): SizeChart => ({
  id,
  name,
  kind: "belts",
  columns,
  rows: Array.from({ length: rows }, (_, i) => columns.map((_, j) => `${30 + i}.${j}`)),
  note: "",
  version: 1,
  products: 0,
  live_products: 0,
  updated_by_name: "QA",
  updated_at: "2026-12-18T10:00:00Z",
});

function Harness({ start = "c1", onChange }: { start?: string; onChange: (id: string) => void }) {
  const [v, setV] = useState(start);
  return (
    <SizeChartField
      value={v}
      disabled={false}
      onChange={(id) => {
        setV(id);
        onChange(id);
      }}
    />
  );
}

function show(start?: string) {
  const onChange = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <Harness start={start} onChange={onChange} />
    </QueryClientProvider>,
  );
  return onChange;
}

describe("SizeChartField", () => {
  it("previews the linked chart without sliding sideways, and changes or removes it from a list", async () => {
    stubApi([(url) => (url.endsWith("/v1/size-charts") ? [200, { items: [chart("c1", "Belts by waist", 7), chart("c2", "Belts slim", 2, ["Size", "Waist"])] }] : undefined)]);
    const onChange = show();
    const table = await screen.findByRole("table");
    // Three measurements and four sizes at most, the rest named in words.
    expect(within(table).getAllByRole("columnheader").map((c) => c.textContent)).toEqual(["Belt size", "Waist (in)", "Waist (cm)"]);
    expect(within(table).getAllByRole("row")).toHaveLength(5);
    expect(screen.getByText("And 3 sizes more, 1 more measurement.")).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /Change chart/ }));
    const list = await screen.findByRole("dialog", { name: "Choose a size chart" });
    await user.click(within(list).getByRole("button", { name: /Belts slim/ }));
    expect(onChange).toHaveBeenLastCalledWith("c2");
    await waitFor(() => expect(screen.getByText("Belts slim")).toBeInTheDocument());

    await user.click(screen.getByRole("button", { name: /Change chart/ }));
    await user.click(within(await screen.findByRole("dialog", { name: "Choose a size chart" })).getByRole("button", { name: "No size chart" }));
    expect(onChange).toHaveBeenLastCalledWith("");
    expect(await screen.findByText(/No size chart yet/)).toBeInTheDocument();
  });

  it("makes a new chart from the usual measurements and links it the moment it is added", async () => {
    const made = chart("new1", "Belts by waist", 7, ["Belt size", "Waist (in)", "Waist (cm)"]);
    let items: SizeChart[] = [];
    const { calls } = stubApi([
      (url, init) => {
        if (!url.endsWith("/v1/size-charts")) return undefined;
        if (init.method !== "POST") return [200, { items }];
        items = [made];
        return [201, made];
      },
    ]);
    const onChange = show("");
    const user = userEvent.setup();
    expect(await screen.findByText(/No size chart yet/)).toBeInTheDocument();
    // No charts yet, so only Make a new chart is offered.
    expect(screen.queryByRole("button", { name: /Choose a chart/ })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Make a new chart/ }));
    await user.click(within(await screen.findByRole("dialog", { name: "Make a new chart" })).getByRole("button", { name: /Belts by waist/ }));
    const sheet = await screen.findByRole("dialog", { name: "New size chart" });
    await user.click(within(sheet).getByRole("button", { name: "Add chart" }));
    await waitFor(() => expect(onChange).toHaveBeenCalledWith("new1"));
    expect(calls.some((c) => c.init.method === "POST")).toBe(true);
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "New size chart" })).not.toBeInTheDocument());
    expect(await screen.findByRole("table")).toBeInTheDocument();
  });

  it("asks before closing a new chart that was never added, and keeps it when told to stay", async () => {
    stubApi([(url) => (url.endsWith("/v1/size-charts") ? [200, { items: [] }] : undefined)]);
    show("");
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: /Make a new chart/ }));
    await user.click(within(await screen.findByRole("dialog", { name: "Make a new chart" })).getByRole("button", { name: /Hats by head size/ }));
    await screen.findByRole("dialog", { name: "New size chart" });
    await user.keyboard("{Escape}");
    const ask = await screen.findByRole("dialog", { name: "Leave this chart?" });
    await user.click(within(ask).getByRole("button", { name: "Cancel" }));
    expect(screen.getByRole("dialog", { name: "New size chart" })).toBeInTheDocument();
    await user.keyboard("{Escape}");
    await user.click(within(await screen.findByRole("dialog", { name: "Leave this chart?" })).getByRole("button", { name: "Leave it" }));
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "New size chart" })).not.toBeInTheDocument());
  });
});
