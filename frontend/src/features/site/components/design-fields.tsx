"use client";

import { Globe, Sparkles, Store, Users, type LucideIcon } from "lucide-react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { useSession } from "@/features/auth/components/session-provider";

import type { Design } from "../api/schemas";

type Which = "old" | "new";
type Who = Exclude<Design, "current">;

const STORES = [
  { value: "old", label: "Old store", icon: Store },
  { value: "new", label: "New store", icon: Sparkles },
] as const satisfies readonly { value: Which; label: string; icon: LucideIcon }[];

const AUDIENCES = [
  { value: "team", label: "Team only", icon: Users },
  { value: "everyone", label: "Everyone", icon: Globe },
] as const satisfies readonly { value: Who; label: string; icon: LucideIcon }[];

/** What each position means, said under the switch. */
const SAYS: Record<Design, string> = {
  current: "Everyone sees the old store.",
  team: "Devices marked with the Do not count link see the new store. Shoppers still see the old store.",
  everyone: "Everyone sees the new store, on the same addresses.",
};

export const DESIGN_REFUSED = "Only owners and admins change the store design.";

type Props = { value: Design; error?: string; disabled: boolean; onChange: (next: Design) => void };

/**
 * The store design switch (Phase 19a), in two steps: the old store or the new one, then who sees the new one.
 * Picking the new store starts at Team only. Only owners and admins move it (the server refuses anyone else);
 * the rest see the choice and why they cannot move it.
 */
export function DesignFields({ value, error, disabled, onChange }: Props) {
  const allowed = useSession().can("store.design");
  const shut = disabled || !allowed;
  return (
    <div data-site-field="design" tabIndex={-1} className="grid gap-2 outline-none">
      <ChoiceToggle
        label="Store design"
        options={STORES}
        value={value === "current" ? "old" : "new"}
        disabled={shut}
        onChange={(next) => onChange(next === "old" ? "current" : "team")}
      />
      {value === "current" ? null : (
        <ChoiceToggle label="Who sees the new store" options={AUDIENCES} value={value} disabled={shut} onChange={onChange} />
      )}
      <p className="text-xs text-pretty text-muted-foreground">{SAYS[value]} It changes when you publish.</p>
      {allowed ? null : <p className="text-xs text-pretty text-muted-foreground">{DESIGN_REFUSED}</p>}
      {error ? <p className="text-sm text-danger">{error}</p> : null}
    </div>
  );
}
