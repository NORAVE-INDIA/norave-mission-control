import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import type { SizeChart } from "../api/size-charts";
import { STARTING_CHARTS } from "../lib/size-chart";
import { SizeChartCard } from "./size-chart-card";

afterEach(() => vi.unstubAllGlobals());

const saved: SizeChart = {
  id: "c1", name: "Hats by head size", kind: "hats", columns: ["Hat size", "Head (cm)"], rows: [["7", "56"]], note: "",
  version: 3, products: 2, live_products: 1, updated_by_name: "QA Owner", updated_at: "2026-12-04T00:00:00Z",
};

function show(ui: React.ReactNode, answer?: (body: Record<string, unknown>) => [number, unknown]) {
  const api = stubApi([(url, init) => (url.includes("/v1/size-charts") && init.method !== "GET" ? (answer?.(JSON.parse(String(init.body))) ?? [200, saved]) : undefined)]);
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>{ui}</QueryClientProvider>);
  return api;
}

describe("size chart card", () => {
  it("adds a chart from a starting table, and shows a problem on the table under it", async () => {
    const user = userEvent.setup();
    const { calls } = show(<SizeChartCard start={STARTING_CHARTS.full_sleeve} editable onClosed={() => {}} />, () => [
      400,
      { error: { code: "VALIDATION", message: "Please check the highlighted fields.", fields: { "columns.1": "Name the column, like Head (cm)." } } },
    ]);
    await user.click(screen.getByRole("button", { name: "Add chart" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "POST")).toBe(true));
    const body = JSON.parse(String(calls.find((c) => c.init.method === "POST")?.init.body));
    expect(body).toMatchObject({ kind: "full_sleeve", version: 0, columns: STARTING_CHARTS.full_sleeve.columns });
    expect(await screen.findByText("Name the column, like Head (cm).")).toBeInTheDocument();
    expect(screen.getByLabelText("Column 2 name")).toHaveAttribute("aria-invalid", "true");
  });

  it("puts the saved chart back on Discard, and says how many products show it", async () => {
    const user = userEvent.setup();
    show(<SizeChartCard chart={saved} editable />);
    expect(screen.getByText(/Linked to 2 products, 1 on the store/)).toBeInTheDocument();
    const name = screen.getByLabelText("Name");
    await user.clear(name);
    await user.type(name, "Hats");
    expect(screen.getByText("Live on 1 product once saved.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Discard" }));
    expect(screen.getByLabelText("Name")).toHaveValue("Hats by head size");
  });

  it("shows a role that cannot change charts the chart, without a way to change it", () => {
    show(<SizeChartCard chart={saved} editable={false} />);
    expect(screen.getByLabelText("Name")).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Save chart" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Delete" })).toBeNull();
  });

  it("never offers to delete a chart when which products use it could not be read", async () => {
    const user = userEvent.setup();
    stubApi([(url) => (url.endsWith("/products") ? [503, { error: { code: "UNAVAILABLE", message: "Try again." } }] : undefined)]);
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
        <SizeChartCard chart={saved} editable />
      </QueryClientProvider>,
    );
    await user.click(screen.getByRole("button", { name: "Delete" }));
    expect(await screen.findByText(/could not be read just now, so it cannot be deleted yet/)).toBeInTheDocument();
    expect(screen.queryByText("No product uses it. It cannot be brought back.")).toBeNull();
    expect(screen.getByRole("button", { name: "Delete chart" })).toBeDisabled();
  });
});
