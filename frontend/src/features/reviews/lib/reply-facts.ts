import type { Review } from "../api/schemas";

/**
 * What Write it for me writes a reply from (E8c): the piece, the stars and the shopper's words. Never their name, so
 * nothing that says who they are leaves for the AI.
 */
export function replyFacts(r: Review): string {
  const piece = [r.piece, r.size, r.colour].filter(Boolean).join(", ");
  return [piece ? `Piece: ${piece}` : "", `Stars: ${r.stars} of 5`, r.body.trim() ? `Their review: ${r.body.trim()}` : "They left stars and no words."]
    .filter(Boolean)
    .join("\n");
}
