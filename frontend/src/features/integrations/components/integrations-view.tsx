"use client";

import { Plug } from "lucide-react";

import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useIntegrations } from "../api/hooks";
import { IntegrationCard } from "./integration-card";
import { PaymentsSwitch } from "./payments-switch";

/** The outside services NORAVE connects to. Most are live; the rest switch on in their own steps. */
export function IntegrationsView() {
  const { can } = useSession();
  const list = useIntegrations(can("integrations.view"));
  const notConfigured = list.error instanceof ApiError && list.error.code === "VAULT_NOT_CONFIGURED";
  return (
    <>
      <PageHeader title="Integrations" description="The services Mission Control and the store rely on. Their keys are locked in the Vault." />
      {list.isPending ? (
        <IntegrationsSkeleton />
      ) : list.isError ? (
        <div className="border border-border">
          <EmptyState
            icon={Plug}
            title={notConfigured ? "The Vault is not switched on here yet" : "Integrations did not load"}
            text={notConfigured ? "Its locking key is missing on this server. Once it is added, this page works." : errorMessage(list.error)}
            action={
              notConfigured ? undefined : (
                <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void list.refetch()}>
                  Try again
                </Button>
              )
            }
          />
        </div>
      ) : list.data.items.length === 0 ? (
        <div className="border border-border">
          <EmptyState icon={Plug} title="No integrations yet" />
        </div>
      ) : (
        <div className="grid items-start gap-6 xl:grid-cols-2">
          {list.data.items.map((i) => (
            <IntegrationCard
              key={i.key}
              integration={i}
              canManage={can("integrations.manage")}
              extra={i.key === "razorpay" && i.status === "live" ? <PaymentsSwitch rights={{ canSwitch: can("payments.switch"), canLive: can("payments.live") }} /> : undefined}
            />
          ))}
        </div>
      )}
    </>
  );
}

/** Cards shaped like the real ones while they load. */
export function IntegrationsSkeleton() {
  return (
    <div aria-hidden className="grid items-start gap-6 xl:grid-cols-2">
      {[2, 0, 0, 0].map((fields, c) => (
        <section key={c} className="border border-border bg-background">
          <div className="flex items-start justify-between gap-4 border-b border-border px-4 py-3 sm:px-5">
            <div className="flex flex-1 flex-col gap-1.5">
              <Skeleton className={`h-3.5 ${skeletonWidth(c)} max-w-40`} />
              <Skeleton className={`h-3 ${skeletonWidth(c + 3)} max-w-64`} />
            </div>
            <Skeleton className="h-5 w-24" />
          </div>
          <div className="flex flex-col gap-4 p-4 sm:p-5">
            {Array.from({ length: fields }, (_, i) => (
              <div key={i} className="flex flex-col gap-1.5">
                <Skeleton className="h-3.5 w-20" />
                <Skeleton className="h-11 w-full sm:h-9" />
              </div>
            ))}
            <Skeleton className={`h-3 ${skeletonWidth(c + 1)} max-w-56`} />
            <Skeleton className="h-11 w-full sm:ml-auto sm:h-9 sm:w-32" />
          </div>
        </section>
      ))}
    </div>
  );
}
