"use client";

import { Globe, Store, Users, type LucideIcon } from "lucide-react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { useSession } from "@/features/auth/components/session-provider";

import type { Design } from "../api/schemas";

const DESIGNS = [
  { value: "current", label: "Current store", icon: Store },
  { value: "team", label: "Team only", icon: Users },
  { value: "everyone", label: "Everyone", icon: Globe },
] as const satisfies readonly { value: Design; label: string; icon: LucideIcon }[];

/** What each position means, said under the switch. */
const SAYS: Record<Design, string> = {
  current: "Everyone sees today's store.",
  team: "Devices marked with the Do not count link see the new store. Shoppers still see today's store.",
  everyone: "Everyone sees the new store, on the same addresses.",
};

export const DESIGN_REFUSED = "Only owners and admins change the store design.";

type Props = { value: Design; error?: string; disabled: boolean; onChange: (next: Design) => void };

/**
 * The store design switch (Phase 19a): today's store, the new store for the team, or for everyone. Only owners and
 * admins move it (the server refuses anyone else); the rest see the choice and why they cannot move it.
 */
export function DesignFields({ value, error, disabled, onChange }: Props) {
  const allowed = useSession().can("store.design");
  return (
    <div data-site-field="design" tabIndex={-1} className="grid gap-2 outline-none">
      <ChoiceToggle label="Store design" options={DESIGNS} value={value} disabled={disabled || !allowed} onChange={onChange} className="grid-cols-1 min-[400px]:grid-cols-3" />
      <p className="text-xs text-pretty text-muted-foreground">{SAYS[value]} It changes when you publish.</p>
      {allowed ? null : <p className="text-xs text-pretty text-muted-foreground">{DESIGN_REFUSED}</p>}
      {error ? <p className="text-sm text-danger">{error}</p> : null}
    </div>
  );
}
