import { describe, expect, it } from "vitest";

import type { TicketDetail } from "../api/schemas";
import { replyFacts } from "./reply-facts";

const msg = (author: "shopper" | "team" | "note", body: string) => ({ author, body, at: "2026-12-18T05:00:00Z", by: "" });
const ticket = (messages: ReturnType<typeof msg>[]) => ({ topic: "size_exchange", messages }) as unknown as TicketDetail;

describe("replyFacts", () => {
  it("names what happened and the talk, never the team's notes", () => {
    const out = replyFacts(ticket([msg("shopper", "The boots are tight."), msg("note", "Called her, no answer."), msg("team", "We can exchange them.")]));
    expect(out).toContain("Shopper: The boots are tight.");
    expect(out).toContain("NORAVÉ: We can exchange them.");
    expect(out).not.toContain("Called her");
    expect(out.startsWith("What happened: ")).toBe(true);
  });

  it("keeps the newest messages when a long talk passes the limit", () => {
    const out = replyFacts(ticket([msg("shopper", `first ${"a".repeat(3000)}`), msg("shopper", `last ${"b".repeat(2000)}`)]));
    expect(out.length).toBeLessThanOrEqual(3800);
    expect(out).toContain("last ");
    expect(out).not.toContain("first ");
  });
});
