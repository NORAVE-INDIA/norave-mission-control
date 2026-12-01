import type { Integration } from "../api/schemas";

export type IntegrationState = "connected" | "not_set_up" | "test_failed" | "untested" | "later";

/** "S17" from whatever the server says ("S17", "s17", 17, "Step 17"). */
export function stepLabel(step: Integration["available_in_step"]): string {
  const raw = String(step ?? "")
    .replace(/^step\s*/i, "")
    .replace(/^s/i, "")
    .trim();
  return raw ? `S${raw}` : "";
}

/** Where an integration stands: switched on later, empty, saved but never checked, working, or failing. */
export function integrationState(i: Integration): IntegrationState {
  if (i.status === "later") return "later";
  if (i.fields.length === 0 || i.fields.some((f) => !f.set && !f.optional)) return "not_set_up";
  if (i.last_test_ok === false) return "test_failed";
  if (i.last_test_ok === true) return "connected";
  return "untested";
}

export function stateLabel(state: IntegrationState, step: Integration["available_in_step"]): string {
  switch (state) {
    case "connected":
      return "Connected";
    case "not_set_up":
      return "Not set up";
    case "test_failed":
      return "Test failed";
    case "untested":
      return "Not tested yet";
    case "later": {
      const s = stepLabel(step);
      return s ? `Coming in step ${s}` : "Coming later";
    }
  }
}

/** What the store does with this integration, in a sentence, or nothing. */
export function storeUsesLine(uses: Integration["store_uses"]): string | null {
  if (uses === true) return "The store uses these settings too, and gets them when you save.";
  if (typeof uses === "string" && uses.trim()) return uses.trim();
  if (Array.isArray(uses) && uses.length > 0) return `The store uses ${uses.join(", ")}.`;
  return null;
}

type Typed = { public: Record<string, string>; secret: Record<string, string> };

/** Problems with what was typed: a setting that was never saved cannot be left empty, unless it is optional. */
export function missingFields(i: Integration, typed: Typed): Record<string, string> {
  const out: Record<string, string> = {};
  for (const f of i.fields) {
    if (f.set || f.optional) continue;
    const v = f.secret ? typed.secret[f.key] : typed.public[f.key];
    if (!v || v.trim() === "") out[f.key] = `Enter the ${f.label.toLowerCase()}.`;
  }
  return out;
}

/** The body for a save. Empty keeps what is saved, so an untouched secret goes as an empty string. */
export function saveBody(i: Integration, typed: Typed): Record<string, string> {
  const out: Record<string, string> = {};
  for (const f of i.fields) out[f.key] = f.secret ? (typed.secret[f.key] ?? "") : (typed.public[f.key] ?? "").trim();
  return out;
}

/** True when something was changed: a public setting differs, or a secret was typed. */
export function isDirty(i: Integration, typed: Typed): boolean {
  return i.fields.some((f) => (f.secret ? (typed.secret[f.key] ?? "") !== "" : (typed.public[f.key] ?? "").trim() !== (f.value ?? "")));
}
