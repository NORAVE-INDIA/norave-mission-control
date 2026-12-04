import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { ComplaintsPart } from "./complaints-part";

describe("complaints on a person", () => {
  it("lists each complaint in words, opening it on Complaints", () => {
    render(
      <ComplaintsPart
        complaints={[
          { id: "t1", number: "HLP-7", topic: "size", state: "open", opened_at: "2026-12-04T10:00:00Z", order_number: "NRV-1042" },
          { id: "t2", number: "HLP-3", topic: "damaged", state: "closed", opened_at: "2026-11-20T10:00:00Z", order_number: "NRV-1001" },
        ]}
      />,
    );
    const first = screen.getByRole("link", { name: /HLP-7, Size exchange/ });
    expect(first).toHaveAttribute("href", "/complaints?open=t1");
    expect(first).toHaveTextContent("Waiting for us, order NRV-1042, 4 Dec 2026");
    expect(screen.getByRole("link", { name: /HLP-3, Damaged or wrong piece/ })).toHaveTextContent("Closed");
  });

  it("says when there are none", () => {
    render(<ComplaintsPart complaints={[]} />);
    expect(screen.getByText("No complaints.")).toBeInTheDocument();
  });
});
