import { fireEvent, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";

import { buyerText, fitText, pieceText, type Review, reviewsQuery, reviewStateText } from "./api/schemas";
import { ReviewCard } from "./components/review-card";
import { reviewsHref } from "./components/reviews-link";

let granted: string[] = [];
const mutate = vi.fn();
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("@/features/news/components/news-bits", () => ({ NewsPart: ({ children }: { children: ReactNode }) => children }));
vi.mock("./api/hooks", () => ({ useAnswerReview: () => ({ mutate, isPending: false, variables: undefined }) }));

const review = (over: Partial<Review> = {}): Review => ({
  id: "r1",
  stars: 4,
  body: "Soft leather, sits well.",
  fit: "",
  state: "waiting",
  hide_reason: "",
  photos_shown: true,
  photos: 2,
  reply: "",
  written_at: "2026-12-09T09:30:00Z",
  updated_at: "2026-12-09T09:30:00.123456Z",
  decided_at: null,
  decided_by: "",
  first_name: "Aarav",
  verified: true,
  product_id: "p1",
  piece: "Ranch Belt",
  size: "34",
  colour: "Brown",
  order_id: "o1",
  number: "NRV-2141",
  test: false,
  went_back: false,
  ...over,
});

// The answer comes back at once, unless a test holds it.
type Opts = { onSettled?: () => void };
beforeEach(() => {
  mutate.mockReset();
  mutate.mockImplementation((_: unknown, opts?: Opts) => opts?.onSettled?.());
});

describe("reviews in words", () => {
  it("names the buyer the way the store does", () => {
    expect(buyerText({ first_name: "Aarav", verified: true })).toBe("Verified buyer, Aarav");
    expect(buyerText({ first_name: "", verified: true })).toBe("Verified buyer");
    expect(buyerText({ first_name: "Aarav", verified: false })).toBe("Not a buyer, Aarav");
  });

  it("says where a review stands, with the hide reason and photos kept off", () => {
    expect(reviewStateText(review())).toBe("Waiting to be read");
    expect(reviewStateText(review({ state: "shown" }))).toBe("Shown on the store");
    expect(reviewStateText(review({ state: "shown", photos_shown: false }))).toBe("Shown on the store, without its photos");
    expect(reviewStateText(review({ state: "hidden", hide_reason: "personal" }))).toBe("Hidden: personal details");
  });

  it("says the piece as chosen", () => {
    expect(pieceText(review())).toBe("Ranch Belt, size 34, Brown");
    expect(pieceText(review({ piece: "", size: "", colour: "" }))).toBe("A piece");
  });

  it("says how the buyer says it fitted, and nothing when they did not say (U5)", () => {
    expect(fitText(review({ fit: "true" }))).toBe("Fit: true to size");
    expect(fitText(review({ fit: "small" }))).toBe("Fit: runs small");
    expect(fitText(review({ fit: "large" }))).toBe("Fit: runs large");
    expect(fitText(review())).toBe("");
  });

  it("keeps the tab and what the page was opened from in the address", () => {
    expect(reviewsQuery({ tab: "waiting", page: 1, size: 20 })).toBe("tab=waiting&page=1&size=20");
    expect(reviewsQuery({ tab: "all", page: 2, size: 50, order: "o1" })).toBe("tab=all&page=2&size=50&order=o1");
    expect(reviewsHref("person", "c 1")).toBe("/reviews?tab=all&person=c%201");
  });
});

describe("a review card", () => {
  it("approves with the version read, and without photos when asked", () => {
    granted = ["reviews.manage", "orders.view"];
    render(<ReviewCard review={review()} onDone={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: "Approve" }));
    expect(mutate.mock.calls[0][0]).toEqual({ id: "r1", seen: "2026-12-09T09:30:00.123456Z", action: "approve" });
    fireEvent.click(screen.getByRole("button", { name: "Approve without photos" }));
    expect(mutate.mock.calls[1][0]).toMatchObject({ action: "approve_words" });
    expect(screen.getByRole("link", { name: "order NRV-2141" })).toHaveAttribute("href", "/orders?open=o1");
    expect(screen.getByRole("img", { name: "4 of 5 stars" })).toBeInTheDocument();
  });

  it("sends a second tap only once the first answer is back", () => {
    granted = ["reviews.manage"];
    mutate.mockImplementation(() => {});
    render(<ReviewCard review={review()} onDone={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: "Approve" }));
    fireEvent.click(screen.getByRole("button", { name: "Approve" }));
    expect(mutate).toHaveBeenCalledTimes(1);
  });

  it("offers no photo choice on a review without photos", () => {
    granted = ["reviews.manage"];
    render(<ReviewCard review={review({ photos: 0 })} onDone={vi.fn()} />);
    expect(screen.queryByRole("button", { name: "Approve without photos" })).toBeNull();
  });

  it("shows a hidden review again, with no reply or hide", () => {
    granted = ["reviews.manage"];
    render(<ReviewCard review={review({ state: "hidden", hide_reason: "abuse" })} onDone={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: "Show again" }));
    expect(mutate.mock.calls[0][0]).toMatchObject({ action: "approve" });
    expect(screen.queryByRole("button", { name: "Reply" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Hide" })).toBeNull();
  });

  it("says a hidden review whose photos were held back comes back with the words only", () => {
    granted = ["reviews.manage"];
    render(<ReviewCard review={review({ state: "hidden", hide_reason: "personal", photos_shown: false })} onDone={vi.fn()} />);
    expect(screen.getByText("Shown again, the store shows the words only, not these photos.")).toBeInTheDocument();
  });

  it("asks why before hiding, from the review rules only", () => {
    granted = ["reviews.manage"];
    render(<ReviewCard review={review({ state: "shown" })} onDone={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: "Hide" }));
    fireEvent.click(screen.getByRole("button", { name: "Hide the review" }));
    expect(mutate).not.toHaveBeenCalled();
    expect(screen.getByText("Choose why it is hidden.")).toBeInTheDocument();
  });

  it("tells a role that may only read who answers, and links the order only for those who see orders", () => {
    granted = ["catalog.view"];
    render(<ReviewCard review={review({ reply: "Thank you, Aarav.", state: "shown", test: true, went_back: true })} onDone={vi.fn()} />);
    expect(screen.getByText("Only owners, admins and editors answer reviews.")).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByRole("link", { name: "order NRV-2141" })).toBeNull();
    expect(screen.getByText("Thank you, Aarav.")).toBeInTheDocument();
    expect(screen.getByText(/went back to us/)).toBeInTheDocument();
    expect(screen.getByText("Test")).toBeInTheDocument();
  });
});
