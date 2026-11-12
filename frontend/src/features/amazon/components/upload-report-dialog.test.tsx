import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { UploadReportDialog } from "./upload-report-dialog";

afterEach(() => vi.unstubAllGlobals());

describe("UploadReportDialog", () => {
  it("keeps Upload off until a file is chosen, then sends it and reports back", async () => {
    const { calls } = stubApi([(u) => (u.endsWith("/v1/amazon/checks/report") ? [201, { id: "c1", source: "report", file_name: "r.txt", status: "done", listings: 2, products: 2, differing: 1, error: null, created_by_name: "Simran", created_at: "2026-11-12T10:15:00Z" }] : undefined)]);
    const done = vi.fn();
    render(
      <QueryClientProvider client={new QueryClient()}>
        <UploadReportDialog open onOpenChange={vi.fn()} onDone={done} />
      </QueryClientProvider>,
    );
    const submit = screen.getByRole("button", { name: "Upload and compare" });
    expect(submit).toBeDisabled();
    await userEvent.upload(screen.getByLabelText("Report file"), new File(["seller-sku\tprice\n"], "r.txt", { type: "text/plain" }));
    expect(submit).toBeEnabled();
    await userEvent.click(submit);
    await waitFor(() => expect(done).toHaveBeenCalledWith(1));
    expect(calls[0].init.body).toBeInstanceOf(FormData);
  });
});
