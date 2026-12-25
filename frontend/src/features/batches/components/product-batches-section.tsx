"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { EditorSection } from "@/features/catalog/components/editor-section";

import { useBatches } from "../api/hooks";
import { dayLabel } from "../lib/batch";
import { BatchStateBadge, DispatchClock, ReservedBar } from "./batch-parts";
import { BatchPlanDialog } from "./batch-plan-dialog";

type Props = {
  productId: string;
  productName: string;
  /** A live product: only a live product's batch can open. */
  live: boolean;
  deleted: boolean;
};

/** The product's pre-order batches, newest moving first, and the button to plan the next one. */
export function ProductBatchesSection({ productId, productName, live, deleted }: Props) {
  const { can } = useSession();
  const router = useRouter();
  const [planning, setPlanning] = useState(false);
  const { data, isPending, error } = useBatches(productId, 1, 100); // a product has a handful of batches
  const open = data?.items.find((b) => b.state === "open");
  const action =
    can("batches.manage") && !deleted ? (
      <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" onClick={() => setPlanning(true)}>
        Plan a batch
      </Button>
    ) : null;
  return (
    <EditorSection id="batches" title="Batches" description="Pre-order batches: how many pieces, when reservations close and when they are dispatched." action={action}>
      <div className="flex flex-col gap-4">
        {open ? <p className="text-sm text-foreground">While {open.label} is open, this product stays Pre-order on the store.</p> : null}
        {!live ? <p className="text-sm text-muted-foreground">Publish the product before opening a batch.</p> : null}
        {error ? (
          <p role="alert" className="text-sm text-danger">
            The batches could not load. Please try again.
          </p>
        ) : isPending ? (
          <Skeleton className="h-16 w-2/3" />
        ) : data.items.length === 0 ? (
          <p className="text-sm text-muted-foreground">No batch yet.</p>
        ) : (
          <ul className="divide-y divide-border border-y border-border">
            {data.items.map((b) => (
              <li key={b.id}>
                <Link href={`/batches/${b.id}`} className="grid gap-3 py-3 outline-none hover:bg-muted/40 focus-visible:ring-2 focus-visible:ring-ring sm:grid-cols-[8rem_7rem_1fr_9rem] sm:items-center sm:px-2">
                  <span className="text-sm font-medium text-foreground">{b.label}</span>
                  <BatchStateBadge state={b.state} />
                  <ReservedBar batch={b} />
                  <span className="flex flex-col gap-0.5 text-sm">
                    <span className="text-muted-foreground">Closes {dayLabel(b.closes_on)}</span>
                    <DispatchClock batch={b} />
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </div>
      {planning ? (
        <BatchPlanDialog
          productId={productId}
          productName={productName}
          onClose={() => setPlanning(false)}
          onSaved={(b) => {
            // The form closes first: this page stays alive behind the batch, so Back must not find it open.
            setPlanning(false);
            router.push(`/batches/${b.id}`);
          }}
        />
      ) : null}
    </EditorSection>
  );
}
