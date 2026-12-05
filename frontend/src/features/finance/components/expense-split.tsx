"use client";

import { IndianRupee, Percent, Users } from "lucide-react";
import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { Input } from "@/components/ui/input";
import { formatPaise, parseRupees } from "@/lib/money";

import type { SplitMode } from "../api/expenses";
import { type SplitPerson, splitPreview } from "../lib/expense";

const MODES = [
  { value: "shares", label: "Shares", icon: Users },
  { value: "percent", label: "Percent", icon: Percent },
  { value: "amount", label: "Amount", icon: IndianRupee },
] as const;

/** A typed percent ("33.34") in basis points, or null when it is not one. */
export function percentBP(text: string): number | null {
  const t = text.trim().replace(/%$/, "");
  if (!/^\d{1,3}(\.\d{1,2})?$/.test(t)) return null;
  const [whole, frac = ""] = t.split(".");
  return Number(whole) * 100 + Number(frac.padEnd(2, "0"));
}

/** What each partner typed, read by the mode: percents in basis points or rupees in paise. Empty is 0. */
export function typedValues(mode: SplitMode, typed: Record<string, string>): Record<string, number> | null {
  const out: Record<string, number> = {};
  for (const [id, text] of Object.entries(typed)) {
    if (text.trim() === "") continue;
    const v = mode === "percent" ? percentBP(text) : parseRupees(text);
    if (v === null) return null;
    out[id] = v;
  }
  return out;
}

type Props = {
  total: number;
  mode: SplitMode;
  onMode: (m: SplitMode) => void;
  people: SplitPerson[];
  /** How the partners share by shares: "equally" or their shares, said once above the parts. */
  sharesNote: string;
  typed: Record<string, string>;
  onTyped: (id: string, text: string) => void;
  error?: string;
  disabled: boolean;
};

/**
 * Who pays what (Phase 9b): by the partners' shares, by typed percents or by typed amounts, with each part shown as it
 * will be saved (the server's own rounding), so nobody is surprised by a paisa.
 */
export function ExpenseSplit({ total, mode, onMode, people, sharesNote, typed, onTyped, error, disabled }: Props) {
  const values = mode === "shares" ? {} : typedValues(mode, typed);
  const preview = values === null ? { amounts: null, problem: mode === "percent" ? "Write each percent like 33.34." : "Write each amount like 1,299.50." } : splitPreview(total, mode, people, values);
  return (
    <fieldset className="grid gap-3" disabled={disabled}>
      <legend className="mb-2 text-sm">Split between the partners</legend>
      <ChoiceToggle label="How to split it" options={MODES} value={mode} onChange={onMode} className="flex w-full" itemClassName="grow whitespace-nowrap px-3" />
      {mode === "shares" && people.length > 0 ? <p className="text-xs text-muted-foreground">{sharesNote}</p> : null}
      <ul className="grid gap-1" aria-label="Each partner's part">
        {people.map((p, i) => (
          <li key={p.id} className="flex min-h-11 items-center justify-between gap-3 border-b border-border text-sm last:border-b-0">
            <span className="min-w-0 truncate">{p.name}</span>
            <span className="flex items-center gap-3">
              {mode !== "shares" ? (
                <span className="flex items-center gap-1">
                  {mode === "amount" ? <span aria-hidden className="text-muted-foreground">₹</span> : null}
                  <Input
                    aria-label={`${p.name}'s ${mode === "percent" ? "percent" : "amount in rupees"}`}
                    inputMode="decimal"
                    value={typed[p.id] ?? ""}
                    placeholder="0"
                    onChange={(e) => onTyped(p.id, e.target.value)}
                    className="h-11 w-24 text-right tabular-nums sm:h-9"
                  />
                  {mode === "percent" ? <span aria-hidden className="text-muted-foreground">%</span> : null}
                </span>
              ) : null}
              <span className="w-24 text-right tabular-nums text-foreground" aria-label={preview.amounts ? undefined : "Not worked out yet"}>
                {preview.amounts ? formatPaise(preview.amounts[i]) : "…"}
              </span>
            </span>
          </li>
        ))}
      </ul>
      {error || preview.problem ? (
        <p role="alert" className="text-xs text-danger">
          {error || preview.problem}
        </p>
      ) : null}
    </fieldset>
  );
}
