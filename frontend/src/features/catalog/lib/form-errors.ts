import { ApiError, errorMessage } from "@/lib/api/client";

/** Errors the server sends by code, with the field they belong to. The wording is the server's own, a sentence people can read. */
const CODE_FIELD: Record<string, string> = {
  SLUG_TAKEN: "slug",
  SKU_PREFIX_LOCKED: "sku_prefix",
  MAKER_DATE_MISMATCH: "made_kind",
  NAME_TAKEN: "name",
  SKU_TAKEN: "sku",
};

export type FieldError = { field: string; message: string };

/**
 * Where an API error goes. Field errors (`fields`) are placed by their name, and a few
 * codes name their own field. `known` is the fields the form has: an error for another
 * field comes back as `rest`, to be shown above the buttons instead of being lost.
 */
export function mapApiError(e: unknown, known: readonly string[], rename: (apiName: string) => string | null = (n) => n): { fields: FieldError[]; rest: string | null } {
  if (!(e instanceof ApiError)) return { fields: [], rest: errorMessage(e) };
  const fields: FieldError[] = [];
  let placed = false;
  for (const [name, message] of Object.entries(e.fields ?? {})) {
    const field = rename(name);
    if (field && known.includes(field)) {
      fields.push({ field, message });
      placed = true;
    }
  }
  const byCode = CODE_FIELD[e.code];
  const codeField = byCode ? rename(byCode) : null;
  if (!placed && codeField && known.includes(codeField)) {
    fields.push({ field: codeField, message: e.message });
    placed = true;
  }
  return { fields, rest: placed ? null : e.message };
}
