import type { AmazonCheck, AmazonState } from "../api/schemas";

/** The words for each state of a product or size. */
export const STATE_TEXT: Record<AmazonState, string> = {
  match: "Matches Amazon",
  differs: "Differs from Amazon",
  not_on_amazon: "Not on Amazon",
};

/** Where a check came from, in plain words. */
export function sourceText(c: Pick<AmazonCheck, "source" | "file_name">): string {
  if (c.source === "api") return "Read from Amazon";
  return c.file_name ? `Report ${c.file_name}` : "Uploaded report";
}

/** "2 sizes differ, 1 size not on Amazon" or "All sizes match". */
export function sizesText(differing: number, missing: number): string {
  const parts: string[] = [];
  if (differing > 0) parts.push(`${differing} ${differing === 1 ? "size differs" : "sizes differ"}`);
  if (missing > 0) parts.push(`${missing} ${missing === 1 ? "size" : "sizes"} not on Amazon`);
  return parts.length ? parts.join(", ") : "All sizes match";
}
