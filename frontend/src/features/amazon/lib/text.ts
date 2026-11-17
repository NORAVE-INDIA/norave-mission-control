import type { AmazonCheck, AmazonState } from "../api/schemas";

/** The words for each state of a product or size. */
export const STATE_TEXT: Record<AmazonState, string> = {
  match: "Matches Amazon",
  differs: "Differs from Amazon",
  not_on_amazon: "Not on Amazon",
};

/** Where a check came from, in plain words. midSentence starts it lower case; a file name keeps its own case. */
export function sourceText(c: Pick<AmazonCheck, "source" | "file_name">, midSentence = false): string {
  const t = c.source === "api" ? "Read from Amazon" : c.file_name ? `Report ${c.file_name}` : "Uploaded report";
  return midSentence ? t.charAt(0).toLowerCase() + t.slice(1) : t;
}

/** "2 sizes differ, 1 size not on Amazon" or "All sizes match". */
export function sizesText(differing: number, missing: number): string {
  const parts: string[] = [];
  if (differing > 0) parts.push(`${differing} ${differing === 1 ? "size differs" : "sizes differ"}`);
  if (missing > 0) parts.push(`${missing} ${missing === 1 ? "size" : "sizes"} not on Amazon`);
  return parts.length ? parts.join(", ") : "All sizes match";
}
