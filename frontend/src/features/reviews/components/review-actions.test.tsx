import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

const mutate = vi.fn();
vi.mock("../api/hooks", () => ({ useAnswerReview: () => ({ mutate, isPending: false, variables: undefined }) }));

import type { Review } from "../api/schemas";
import { stubApi } from "@/test/api-mock";

import { replyFacts } from "../lib/reply-facts";
import { ReviewActions } from "./review-actions";

const hidden: Review = {
  id: "r1", stars: 4, body: "Soft leather and the buckle sits flat.", fit: "", state: "hidden", hide_reason: "personal", photos_shown: false, photos: 2,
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

  // E8c: an empty reply offers Write it for me, which sends the piece, the stars and the words, never the name.
  it("writes a reply from the review with one tap, unsaved, with Undo", async () => {
    const { calls } = stubApi([(url) => (url.endsWith("/v1/ai/text") ? [200, { text: "Thank you, the buckle is made to sit flat." }] : undefined)]);
    const shown = { ...hidden, state: "shown" as const };
    render(
      <QueryClientProvider client={new QueryClient()}>
        <ReviewActions review={shown} onDone={vi.fn()} />
      </QueryClientProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Reply" }));
    fireEvent.click(screen.getByRole("button", { name: "Write Your reply for me with AI" }));
    await waitFor(() => expect(screen.getByRole("textbox")).toHaveValue("Thank you, the buckle is made to sit flat."));
    const body = JSON.parse(String(calls[0].init.body));
    expect(body).toEqual({ field: "review.reply", action: "fill", text: replyFacts(shown) });
    expect(body.text).toContain("Soft leather");
    expect(body.text).not.toContain("Aarav");
    expect(screen.getByRole("button", { name: "Undo the AI words in Your reply" })).toBeInTheDocument();
    expect(mutate).not.toHaveBeenCalledWith(expect.objectContaining({ action: "reply" }), expect.anything());
  });
});
