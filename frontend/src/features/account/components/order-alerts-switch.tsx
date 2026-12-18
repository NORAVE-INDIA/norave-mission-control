"use client";

import { Bell, BellOff } from "lucide-react";
import { useId } from "react";

import { LoadFailed } from "@/components/shared/empty-state";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { errorMessage } from "@/lib/api/client";

import { useOrderAlerts, useSetOrderAlerts } from "../api/hooks";
import type { OrderAlerts } from "../api/schemas";

/** What the switch means now, in plain words. */
export function alertsLine(s: OrderAlerts): string {
  if (!s.on) return "Off. Switch it on to get an email each time an order is paid.";
  const money = s.money ? "with what was paid" : "without the amount, as only owners, admins and finance see money";
  return `On. An email for each paid order, within half an hour, ${money}. Test orders say so in the subject.`;
}

/** Your own new order alert switch (S9a-4d), on by default for owners, admins and operations. */
export function OrderAlertsSwitch() {
  const id = useId();
  const alerts = useOrderAlerts(true);
  const set = useSetOrderAlerts();
  if (!alerts.data) {
    if (alerts.isError) return <LoadFailed icon={BellOff} title="Your order alerts did not load" error={alerts.error} onRetry={() => void alerts.refetch()} />;
    return (
      <div aria-busy aria-label="Loading" className="flex items-start justify-between gap-4">
        <div className="flex flex-1 flex-col gap-2">
          <Skeleton className="h-4 w-[55%]" />
          <Skeleton className="h-3 w-[70%]" />
        </div>
        <Skeleton className="h-5 w-9 rounded-full" />
      </div>
    );
  }
  const s = alerts.data;
  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-start justify-between gap-4">
        <div className="flex min-w-0 flex-col gap-1">
          <label htmlFor={id} className="flex items-center gap-2 text-sm text-foreground">
            {s.on ? <Bell aria-hidden className="size-4 text-foreground" strokeWidth={1.5} /> : <BellOff aria-hidden className="size-4 text-muted-foreground" strokeWidth={1.5} />}
            Email me when an order is paid
          </label>
          <p id={`${id}-state`} className="text-xs text-muted-foreground">
            {alertsLine(s)}
          </p>
        </div>
        <Switch id={id} checked={s.on} disabled={set.isPending} onCheckedChange={(on) => set.mutate(on)} aria-describedby={`${id}-state`} />
      </div>
      {set.isPending ? <p aria-live="polite" className="text-xs text-muted-foreground">Saving</p> : null}
      {set.isError ? (
        <p role="alert" className="text-sm text-danger">
          {errorMessage(set.error)}
        </p>
      ) : null}
    </div>
  );
}
