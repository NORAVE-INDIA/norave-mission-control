import type { ExpenseCategory, ExpenseList } from "../api/expenses";

/**
 * Quick add (Phase 9e1): what can be filled for a new expense from a name alone, so adding one is two fields. All local:
 * no network until Save.
 */

/** Words that point to a category, matched against the category's name (category ids differ between databases). */
const WORDS: [RegExp, string][] = [
  [/\b(hosting|domain|software|aws|amazon web|google workspace|gsuite|vercel|github|cloudflare|neon|figma|canva|notion|subscription|app|saas)\b/i, "Software and tools"],
  [/\b(courier|shiprocket|delhivery|bluedart|dtdc|shipping|postage|speed post)\b/i, "Shipping"],
  [/\b(box|boxes|packaging|packing|tape|bubble|mailer|tissue|dust ?bag)\b/i, "Packaging"],
  // Food before marketing, so "snacks for the shoot" is food.
  [/\b(lunch|dinner|breakfast|food|tea|chai|coffee|cafe|restaurant|swiggy|zomato|snacks?|samosa|sweets)\b/i, "Food and refreshments"],
  [/\b(ads?|instagram|facebook|meta|marketing|promotion|influencer|creator|shoot|photographer)\b/i, "Marketing"],
  [/\b(taxi|cab|uber|rapido|train|flight|hotel|travel|fuel|petrol|diesel|toll|parking)\b/i, "Travel"],
  [/\b(stationery|office|printer|paper|ink|chair|desk)\b/i, "Office"],
  [/\b(chartered accountant|accountant|lawyer|legal|consultant|audit)\b/i, "Professional fees"],
  [/\b(gst|trademark|filing|registration|government|govt|stamp|udyam|ip india)\b/i, "Government and filings"],
  [/\b(razorpay fee|amazon fee|marketplace|commission)\b/i, "Marketplace fees"],
  [/\b(leather|belts?|boots?|hats?|wallets?|samples?|stock|tannery|maker|karigar)\b/i, "Stock purchase"],
];

/** The category guessed from words typed (a payee or what it was for), or "" when nothing fits. */
export function guessCategory(text: string, categories: ExpenseCategory[]): string {
  const t = text.trim();
  if (!t) return "";
  for (const [re, name] of WORDS) {
    if (re.test(t)) {
      const c = categories.find((x) => x.name.toLowerCase() === name.toLowerCase());
      if (c) return c.id;
    }
  }
  return "";
}

export type Payee = { name: string; vendorId: string; gstin: string; categoryId: string };

/** Vendors and recent payees that match what is typed, vendors first, each name once, at most five. */
export function matchPayees(typed: string, list: Pick<ExpenseList, "vendors" | "recent">): Payee[] {
  const q = typed.trim().toLowerCase();
  const seen = new Set<string>();
  const out: Payee[] = [];
  const lastCategory = new Map(list.recent.payees.map((p) => [p.vendor_id || p.name.toLowerCase(), p.category_id]));
  const add = (p: Payee) => {
    const key = p.name.toLowerCase();
    if (seen.has(key) || (q && !key.includes(q)) || key === q) return;
    seen.add(key);
    out.push(p);
  };
  for (const v of list.vendors) add({ name: v.name, vendorId: v.id, gstin: v.gstin, categoryId: lastCategory.get(v.id) ?? "" });
  const gstinOf = new Map(list.vendors.map((v) => [v.id, v.gstin]));
  for (const p of list.recent.payees) add({ name: p.name, vendorId: p.vendor_id, gstin: gstinOf.get(p.vendor_id) ?? "", categoryId: p.category_id });
  return out.slice(0, 5);
}

/** The category this payee had last time: by vendor, else by name, else "". */
export function lastCategoryOf(name: string, vendorId: string, list: Pick<ExpenseList, "recent">): string {
  const key = name.trim().toLowerCase();
  const hit = list.recent.payees.find((p) => (vendorId && p.vendor_id === vendorId) || p.name.toLowerCase() === key);
  return hit?.category_id ?? "";
}

/** The categories used most lately, for one tap when nothing could be guessed. */
export function usualCategories(list: Pick<ExpenseList, "recent" | "categories">, n = 4): ExpenseCategory[] {
  const count = new Map<string, number>();
  for (const p of list.recent.payees) count.set(p.category_id, (count.get(p.category_id) ?? 0) + 1);
  return [...list.categories].sort((a, b) => (count.get(b.id) ?? 0) - (count.get(a.id) ?? 0)).slice(0, n);
}
