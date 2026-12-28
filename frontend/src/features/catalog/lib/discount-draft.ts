import { Sparkles, Tickets, UserCheck, Users } from "lucide-react";

import type { Answer } from "@/components/shared/question-steps";
import { formatPaise } from "@/lib/money";

import type { CodePerson, CodeTarget, DiscountCode, DiscountInput } from "../api/discounts";

/** Who a code is for: the first question of New code and the top of the product board, worded once for both. */
export type Who = "new" | "anyone" | "one" | "batch";
export const WHOS: readonly Answer<Who>[] = [
  { value: "new", label: "New shoppers", hint: "Only on someone's first order, like WELCOME10.", icon: Sparkles },
  { value: "anyone", label: "Everyone", hint: "One code every shopper can use, new or not. Good for posts and stories.", icon: Users },
  { value: "one", label: "One shopper", hint: "Only the shopper you choose can use it, signed in to their account. We email them the code.", icon: UserCheck },
  { value: "batch", label: "Many people, one code each", hint: "Many codes that work once each, to give one to each person.", icon: Tickets },
];

/** Who a made code is for. */
export const whoOf = (c: DiscountCode | null): Who => (c?.batch_size ? "batch" : c?.for_person ? "one" : c?.first_order_only ? "new" : "anyone");

/**
 * What picking who a code is for sets. A code for new shoppers shows in the bag unless it is switched off there: they
 * have never heard of it. A batch works once each; leaving one takes that limit off.
 */
export function whoPatch(to: Who, from: Who): Partial<Draft> {
  const patch: Partial<Draft> = { for_person: null, batch_size: null, first_order_only: to === "new", offered: to === "new" };
  if (to === "batch") return { ...patch, batch_size: 50, max_uses: 1 };
  if (to === "new") patch.max_per_person = 1;
  if (from === "batch") patch.max_uses = null;
  return patch;
}

/** Whole rupees as ₹1,500. */
export const rupees = (n: number) => formatPaise(n * 100);

/** A code being made or changed, as the code sheet and the new code questions hold it. */
export type Draft = Omit<DiscountInput, "targets" | "version" | "batch_size" | "for_customer_id"> & {
  targets: CodeTarget[];
  batch_size: number | null;
  /** The one shopper the code is kept for, null for everyone. */
  for_person: CodePerson | null;
};

export const BLANK: Draft = {
  code: "", kind: "percent", value: 10, applies_to: "all", targets: [], min_order_rupees: 0, max_uses: null, max_per_person: 1,
  starts_at: null, ends_at: null, first_order_only: false, offered: false, creator: "", note: "", batch_size: null, for_person: null,
};

export function draftOf(c: DiscountCode | null): Draft {
  if (!c) return BLANK;
  return {
    code: c.code, kind: c.kind, value: c.value, applies_to: c.applies_to, targets: c.targets, min_order_rupees: c.min_order_rupees,
    max_uses: c.max_uses, max_per_person: c.max_per_person, starts_at: c.starts_at, ends_at: c.ends_at,
    first_order_only: c.first_order_only, offered: c.offered, creator: c.creator, note: c.note, batch_size: c.batch_size, for_person: c.for_person,
  };
}

/** What is sent to save a draft: the code in capitals, targets only for chosen products (with each one's saving on a code with one on each), how many only for a new batch. */
export function draftBody(draft: Draft, code: DiscountCode | null): DiscountInput & { id?: string } {
  const { batch_size: size, for_person: person, ...rest } = draft;
  return {
    ...rest,
    ...(code ? {} : { batch_size: size }),
    code: draft.code.trim().toUpperCase(),
    targets:
      draft.applies_to === "each"
        ? draft.targets.map((t) => ({ product_id: t.product_id, variant_id: t.variant_id, kind: t.kind, value: t.value }))
        : draft.applies_to === "chosen"
          ? draft.targets.map((t) => ({ product_id: t.product_id, variant_id: t.variant_id }))
          : [],
    for_customer_id: person?.id ?? "",
    version: code?.version ?? 0,
    id: code?.id,
  };
}

/**
 * Ticks or unticks one thing a code covers (owner, 9 Dec 2026). The whole product (variant_id "") covers every size,
 * now and later, so its single sizes go when it is ticked. A size ticked again is unticked; a size unticked from a
 * whole product leaves every other size of it ticked. sizes are the product's sizes as the picker shows them.
 */
export function toggleTarget(targets: CodeTarget[], t: CodeTarget, sizes: CodeTarget[]): CodeTarget[] {
  const same = (a: CodeTarget) => a.product_id === t.product_id && a.variant_id === t.variant_id;
  const others = targets.filter((x) => x.product_id !== t.product_id);
  const mine = targets.filter((x) => x.product_id === t.product_id);
  const whole = mine.some((x) => x.variant_id === "");
  if (t.variant_id === "") return whole ? others : [...others, t];
  if (whole) return [...others, ...sizes.filter((s) => !same(s))];
  return mine.some(same) ? [...others, ...mine.filter((x) => !same(x))] : [...others, ...mine, t];
}

/** A whole number box shows nothing for 0, so it can be cleared and typed again; the server says when 0 is not allowed. */
export const shown = (n: number) => (n === 0 ? "" : String(n));

/** A code as typed: capitals and no spaces, so "welcome 10" can never be saved (owner, 9 Dec 2026). */
export const codeText = (v: string) => v.replace(/\s+/g, "").toUpperCase();

/** The server's top values (internal/catalog/discounts.go), so a number box stops there while typing. */
export const MAX = { percent: 100, flat: 100000, min: 10000000, uses: 1000000, each: 100, batch: 500 } as const;

/** The digits typed as a whole number, never past max. */
export function whole(v: string, max = Number.POSITIVE_INFINITY): number {
  const n = Number.parseInt(v.replace(/\D/g, ""), 10);
  return Number.isFinite(n) ? Math.min(n, max) : 0;
}

/** One product's own saving on the product board: a percent off, or rupees off each piece (owner, 9 Dec 2026). */
export type Saving = { kind: "percent" | "flat"; value: number };

/** The saving a product starts with when tapped: the last one set, so a run of products takes the same at once. */
export const FIRST_SAVING: Saving = { kind: "percent", value: 10 };

/** Taps a product on the board: on with the given saving, or off when it is on. A product is every size of it. */
export function toggleEach(targets: CodeTarget[], p: Pick<CodeTarget, "product_id" | "product_name">, s: Saving): CodeTarget[] {
  if (targets.some((t) => t.product_id === p.product_id)) return targets.filter((t) => t.product_id !== p.product_id);
  return [...targets, { product_id: p.product_id, variant_id: "", product_name: p.product_name, variant_label: "", kind: s.kind, value: s.value }];
}

/** Changes one product's saving; a new kind starts at its usual amount, so ₹500 never reads as 500%. */
export function setEach(targets: CodeTarget[], productId: string, patch: Partial<Saving>): CodeTarget[] {
  return targets.map((t) => (t.product_id === productId ? { ...t, ...nextSaving(t, patch) } : t));
}

/** A product's saving after a change; a new kind starts at its usual amount, so ₹500 never reads as 500%. */
export function nextSaving(t: Partial<Saving>, patch: Partial<Saving>): Saving {
  const kind = patch.kind ?? t.kind ?? "percent";
  const value = patch.value ?? (patch.kind && patch.kind !== t.kind ? (kind === "percent" ? 10 : 200) : (t.value ?? 0));
  return { kind, value };
}

/** The same saving on every chosen product. */
export function sameForAll(targets: CodeTarget[], s: Saving): CodeTarget[] {
  return targets.map((t) => ({ ...t, kind: s.kind, value: s.value }));
}
