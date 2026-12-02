"use client";

import { Truck } from "lucide-react";

import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";
import { cn } from "@/lib/utils";

import { promiseOf, useDelivery, type Delivery } from "../api/delivery";
import { DeliveryForm } from "./delivery-form";

/** Mirrors the form: the window section and the couriers section. */
export function DeliverySkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="flex flex-col gap-5">
      {Array.from({ length: 2 }, (_, i) => (
        <div key={i} className="grid gap-4 border border-border p-4 sm:p-5">
          <Skeleton className={cn("h-5", skeletonWidth(i))} />
          {Array.from({ length: i === 0 ? 1 : 3 }, (_, j) => (
            <div key={j} className="grid gap-4 md:grid-cols-[14rem_1fr]">
              <Skeleton className="h-9 w-full" />
              <Skeleton className={cn("h-9", skeletonWidth(j + 2))} />
            </div>
          ))}
        </div>
      ))}
    </div>
  );
}

function History({ versions }: { versions: Delivery["versions"] }) {
  if (versions.length === 0) return null;
  return (
    <section aria-labelledby="delivery-history" className="flex flex-col gap-3">
      <h2 id="delivery-history" className="font-display text-lg text-foreground">
        Versions
      </h2>
      <ul className="divide-y divide-border border border-border">
        {versions.map((v) => (
          <li key={v.version} className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-4 py-3 text-sm">
            <span className="text-foreground">
              Version {v.version}, {promiseOf(v.ready_min_days, v.ready_max_days).replace("Leaves us in ", "")}, long on the road after {v.road_days} days, {v.couriers} {v.couriers === 1 ? "courier" : "couriers"}
            </span>
            <span className="text-xs text-muted-foreground">
              {v.created_by_name}, {formatStamp(v.created_at)}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** Delivery: when Ready to ship pieces leave us, and the couriers a parcel can go with. */
export function DeliveryView() {
  const { can } = useSession();
  const delivery = useDelivery();
  const [notice, showNotice] = useTransientMessage(6000);
  const data = delivery.data;

  return (
    <>
      <PageHeader title="Delivery" description="When pieces in stock leave us, and the couriers we send with. A change applies to new orders only." />
      <p role="status" aria-live="polite" className={notice ? "mb-4 border border-border bg-surface px-4 py-3 text-sm text-foreground" : "sr-only"}>
        {notice}
      </p>
      {delivery.isPending ? (
        <DeliverySkeleton />
      ) : delivery.isError && !data ? (
        <div className="border border-border">
          <EmptyState icon={Truck} title="The delivery settings did not load" text={errorMessage(delivery.error)} action={<Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void delivery.refetch()}>Try again</Button>} />
        </div>
      ) : data ? (
        <div className="flex flex-col gap-8">
          <DeliveryForm key={data.version} delivery={data} canManage={can("delivery.manage")} onSaved={showNotice} />
          <History versions={data.versions} />
        </div>
      ) : null}
    </>
  );
}
