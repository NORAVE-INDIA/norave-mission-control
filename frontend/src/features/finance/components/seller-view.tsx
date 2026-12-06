"use client";

import { Stamp } from "lucide-react";

import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";
import { cn } from "@/lib/utils";

import { useSeller, type Seller } from "../api/seller";
import { EwayLimits } from "./eway-limits";
import { SellerForm } from "./seller-form";

/** Mirrors the form: four bordered sections of fields. */
export function SellerSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="flex flex-col gap-5">
      {Array.from({ length: 4 }, (_, i) => (
        <div key={i} className="grid gap-4 border border-border p-4 sm:p-5">
          <Skeleton className={cn("h-5", skeletonWidth(i))} />
          <div className="grid gap-4 md:grid-cols-2">
            <Skeleton className="h-9 w-full" />
            <Skeleton className="h-9 w-full" />
          </div>
        </div>
      ))}
    </div>
  );
}

function History({ versions }: { versions: Seller["versions"] }) {
  if (versions.length === 0) return null;
  return (
    <section aria-labelledby="seller-history" className="flex flex-col gap-3">
      <h2 id="seller-history" className="font-display text-lg text-foreground">
        Versions
      </h2>
      <ul className="divide-y divide-border border border-border">
        {versions.map((v) => (
          <li key={v.version} className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-4 py-3 text-sm">
            <span className="text-foreground">
              Version {v.version}, {v.trade_name}, {v.gstin}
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

/** Seller details: who NORAVE is on its invoices, its logo, signature and invoice numbers. */
export function SellerView() {
  const { can } = useSession();
  const seller = useSeller();
  const [notice, showNotice] = useTransientMessage(6000);
  const data = seller.data;

  return (
    <>
      <PageHeader title="Seller details" description="Who NORAVÉ is on its invoices. Every save is kept as a version, so invoices issued before never change." />
      <p role="status" aria-live="polite" className={notice ? "mb-4 border border-border bg-surface px-4 py-3 text-sm text-foreground" : "sr-only"}>
        {notice}
      </p>
      {seller.isPending ? (
        <SellerSkeleton />
      ) : seller.isError && !data ? (
        <div className="border border-border">
          <EmptyState icon={Stamp} title="The seller details did not load" text={errorMessage(seller.error)} action={<Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void seller.refetch()}>Try again</Button>} />
        </div>
      ) : data ? (
        <div className="flex flex-col gap-8">
          {data.profile === null ? (
            <p className="border border-border bg-surface px-4 py-3 text-sm text-foreground">
              {can("seller.manage") ? "Fill these in once before the first invoice." : "The owner has not filled these in yet."}
            </p>
          ) : null}
          <SellerForm key={data.profile?.version ?? 0} seller={data} canManage={can("seller.manage")} onSaved={showNotice} />
          <EwayLimits />
          <History versions={data.versions} />
        </div>
      ) : null}
    </>
  );
}
