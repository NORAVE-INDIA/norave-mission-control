import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

const mutate = vi.fn();
vi.mock("../api/hooks", () => ({ useAnswerReview: () => ({ mutate, isPending: false, variables: undefined }) }));

import type { Review } from "../api/schemas";
import { ReviewActions } from "./review-actions";

const hidden: Review = {
  id: "r1", stars: 4, body: "Soft leather and the buckle sits flat.", state: "hidden", hide_reason: "personal", photos_shown: false, photos: 2,
  reply: "", written_at: "2026-12-10T09:00:00Z", updated_at: "2026-12-10T09:00:00.123456Z", decided_at: null, decided_by: "", first_name: "Aarav", verified: true,
  product_id: "p1", piece: "The Ranger", size: "M", colour: "", order_id: "o1", number: "NRV-1983", test: false, went_back: false,
};

describe("ReviewActions", () => {
  it("shows a hidden review again as it was: photos held back stay held back", () => {
    render(<ReviewActions review={hidden} onDone={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: "Show again" }));
    expect(mutate).toHaveBeenCalledWith({ id: "r1", seen: hidden.updated_at, action: "approve_words" }, expect.anything());
  });

  it("shows a hidden review with its photos again with its photos", () => {
    mutate.mockReset();
    render(<ReviewActions review={{ ...hidden, photos_shown: true }} onDone={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: "Show again" }));
    expect(mutate).toHaveBeenCalledWith({ id: "r1", seen: hidden.updated_at, action: "approve" }, expect.anything());
  });
});
