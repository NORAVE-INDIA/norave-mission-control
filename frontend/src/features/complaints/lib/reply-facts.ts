import { TOPIC_WORDS, type TicketDetail } from "../api/schemas";

/** The server takes up to 4,000 letters of facts; the newest messages are kept when a talk runs longer. */
const MAX = 3800;

/**
 * What Write it for me writes a reply from (E8c): what happened and the talk so far, shopper and team, newest last.
 * Team notes stay out (they are never for the shopper), and so do names, emails and addresses.
 */
export function replyFacts(t: TicketDetail): string {
  const head = `What happened: ${TOPIC_WORDS[t.topic] ?? t.topic}`;
  const talk = t.messages.filter((m) => m.author !== "note").map((m) => `${m.author === "shopper" ? "Shopper" : "NORAVÉ"}: ${m.body.trim()}`);
  let lines = talk;
  while (lines.length > 1 && [head, ...lines].join("\n").length > MAX) lines = lines.slice(1);
  return [head, ...lines].join("\n").slice(0, MAX);
}
