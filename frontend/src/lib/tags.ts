/** Adding typed or pasted words to a list of tags. */

export type TagRules = { max: number; maxLength: number };

export type AddResult = { values: string[]; duplicates: string[]; tooLong: string[]; overLimit: string[] };

/** Splits on commas and new lines, trims, and drops empty pieces. A paste of "S, M, L" gives three. */
export function splitTags(raw: string): string[] {
  return raw
    .split(/[,\n\r\t]+/)
    .map((t) => t.trim())
    .filter(Boolean);
}

/** The list after adding what was typed. Repeats (ignoring case), long words and anything past the limit are set aside. */
export function addTags(existing: readonly string[], raw: string, rules: TagRules): AddResult {
  const values = [...existing];
  const out: AddResult = { values, duplicates: [], tooLong: [], overLimit: [] };
  for (const tag of splitTags(raw)) {
    if (tag.length > rules.maxLength) out.tooLong.push(tag);
    else if (values.some((v) => v.toLowerCase() === tag.toLowerCase())) out.duplicates.push(tag);
    else if (values.length >= rules.max) out.overLimit.push(tag);
    else values.push(tag);
  }
  return out;
}

/** A plain sentence about what was set aside, or null when everything went in. */
export function tagProblem(r: AddResult, rules: TagRules): string | null {
  if (r.duplicates.length) return `${r.duplicates.join(", ")} is already there.`;
  if (r.tooLong.length) return `Keep each one to ${rules.maxLength} characters.`;
  if (r.overLimit.length) return `You can add at most ${rules.max}.`;
  return null;
}
