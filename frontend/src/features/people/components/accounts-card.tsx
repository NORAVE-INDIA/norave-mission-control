"use client";

import { UserRound } from "lucide-react";

import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { useSession } from "@/features/auth/components/session-provider";

import { useAccountCounts } from "../api/hooks";

/** The Accounts card on the dashboard (S8b-4): every shopper account and the new ones today. Only for people who may
 * look at People, like the People screen. */
export function AccountsCard() {
  const { can } = useSession();
  const allowed = can("people.view");
  const counts = useAccountCounts(allowed);
  if (!allowed) return null;
  if (!counts.data) return counts.error ? <KpiTile href="/people" label="Accounts" icon={UserRound} value={null} emptyText="Could not load" /> : <KpiTileSkeleton />;
  const { total, today } = counts.data;
  return (
    <KpiTile
      href="/people"
      label="Accounts" icon={UserRound}
      value={total === 0 ? null : total.toLocaleString("en-IN")}
      emptyText="No accounts yet"
      hint={total === 0 ? undefined : today === 0 ? "None new today" : today === 1 ? "1 new today" : `${today.toLocaleString("en-IN")} new today`}
    />
  );
}
