"use client";

import { Coins, History, RefreshCw, TrendingUp } from "lucide-react";
import Link from "next/link";
import { memo, useMemo, useState } from "react";

import { dayLabel } from "@/components/shared/date-field";
import { EntityTable, type Column } from "@/components/shared/entity-table";
import { Button, buttonVariants } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { marginHref } from "@/features/finance/lib/margin";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { type CostRow, currentCost, useProductCosts } from "../api/costs";
import type { Product, Variant } from "../api/schemas";
import { CostDialog } from "./cost-dialog";
import { CostHistorySheet } from "./cost-history-sheet";
import { EditorSection } from "./editor-section";
import { variantName } from "./variant-row";

type Line = { v: Variant; cost: CostRow | undefined };

const HistoryButton = memo(function HistoryButton({ line, onHistory }: { line: Line; onHistory: (v: Variant) => void }) {
  return (
    <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" onClick={() => onHistory(line.v)}>
      <History aria-hidden strokeWidth={1.5} />
      History
    </Button>
  );
});

function Cost({ cost }: { cost: CostRow | undefined }) {
  return cost ? <span className="text-sm text-foreground tabular-nums">{formatPaise(cost.cost_paise)}</span> : <span className="text-sm text-muted-foreground">Not set</span>;
}

/**
 * Purchase cost per size (Phase 11b), shown only to owners, admins and finance: what one piece costs to buy now, who it
 * is bought from and since when, with Set cost and each size's history. Kept apart from the product, so saving or
 * publishing the product never touches it and the store never sees it.
 */
export function CostsSection({ product }: { product: Product }) {
  const costs = useProductCosts(product.id);
  const [setting, setSetting] = useState(false);
  const [history, setHistory] = useState<Variant | null>(null);
  const [notice, showNotice] = useTransientMessage(6000);
  const variants = useMemo(() => product.variants.filter((v) => v.status === "active"), [product.variants]);
  const items = costs.data?.items;
  const lines = useMemo<Line[]>(() => variants.map((v) => ({ v, cost: items ? currentCost(items, v.id) : undefined })), [variants, items]);
  const canSet = costs.data?.can_manage === true;
  const { can } = useSession();

  const columns = useMemo<Column<Line>[]>(
    () => [
      { id: "variant", header: "Size", cell: (l) => <div><p className="text-sm font-medium text-foreground">{variantName(l.v)}</p><p className="font-mono text-xs text-muted-foreground">{l.v.sku}</p></div> },
      { id: "cost", header: "Cost of one piece", cell: (l) => <Cost cost={l.cost} /> },
      { id: "vendor", header: "Bought from", cell: (l) => <span className="text-sm text-muted-foreground">{l.cost?.vendor_name || "None"}</span> },
      { id: "since", header: "Since", cell: (l) => <span className="text-sm text-muted-foreground tabular-nums">{l.cost ? dayLabel(l.cost.starts_on) : "None"}</span> },
      { id: "actions", header: "Actions", cell: (l) => <HistoryButton line={l} onHistory={setHistory} /> },
    ],
    [],
  );

  const card = (l: Line) => (
    <div className="flex flex-col gap-2">
      <div className="flex items-start justify-between gap-3">
        <div>
          <p className="text-sm font-medium text-foreground">{variantName(l.v)}</p>
          <p className="font-mono text-xs text-muted-foreground">{l.v.sku}</p>
        </div>
        <Cost cost={l.cost} />
      </div>
      {l.cost ? <p className="text-xs text-muted-foreground">{`${l.cost.vendor_name ? `${l.cost.vendor_name}, s` : "S"}ince ${dayLabel(l.cost.starts_on)}`}</p> : null}
      <div>
        <HistoryButton line={l} onHistory={setHistory} />
      </div>
    </div>
  );

  return (
    <EditorSection
      id="costs"
      title="Purchase cost"
      description="What one piece of each size costs to buy, before delivery and packing. Only owners, admins and finance see this, and shoppers never do."
      action={
        <div className="flex flex-wrap items-center justify-end gap-2">
          {can("money.view") ? (
            // What the product earned at these costs (13b): Margin, by size, for this product.
            <Link href={marginHref({ product: product.id }, "sizes")} className={cn(buttonVariants({ variant: "outline" }), "h-11 gap-2 px-3 sm:h-9")}>
              <TrendingUp aria-hidden className="size-4" strokeWidth={1.5} />
              See what it earned
            </Link>
          ) : null}
          <Button type="button" className="h-11 px-3 sm:h-9" disabled={!canSet || variants.length === 0} onClick={() => setSetting(true)}>
            <Coins aria-hidden strokeWidth={1.5} />
            Set cost
          </Button>
        </div>
      }
    >
      <div className="grid gap-3">
        {costs.data && !canSet ? <p className="text-sm text-muted-foreground">Only owners, admins and finance set purchase costs.</p> : null}
        <p role="status" aria-live="polite" className={notice ? "border border-border bg-surface px-4 py-3 text-sm text-foreground" : "sr-only"}>
          {notice}
        </p>
        {variants.length === 0 ? (
          <p className="py-4 text-sm text-muted-foreground">Create sizes first. Costs belong to sizes.</p>
        ) : costs.isPending ? (
          <CostsSkeleton rows={variants.length} />
        ) : costs.isError ? (
          <div className="flex flex-wrap items-center gap-3 py-2">
            <p role="alert" className="text-sm text-danger">
              {errorMessage(costs.error)}
            </p>
            <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" onClick={() => void costs.refetch()}>
              <RefreshCw aria-hidden strokeWidth={1.5} />
              Try again
            </Button>
          </div>
        ) : (
          <div className="border border-border">
            <EntityTable wide label="Purchase cost by size" columns={columns} rows={lines} rowKey={(l) => l.v.id} renderCard={card} />
          </div>
        )}
      </div>
      {costs.data ? <CostDialog productId={product.id} variants={variants} costs={costs.data} open={setting} onClose={() => setSetting(false)} onDone={showNotice} /> : null}
      <CostHistorySheet size={history && items ? { label: `${variantName(history)} (${history.sku})`, rows: items.filter((r) => r.variant_id === history.id) } : null} onClose={() => setHistory(null)} />
    </EditorSection>
  );
}

export function CostsSkeleton({ rows }: { rows: number }) {
  return (
    <div aria-busy aria-label="Loading" className="divide-y divide-border border border-border">
      {Array.from({ length: Math.min(rows, 6) }, (_, i) => (
        <div key={i} className="flex items-center justify-between gap-4 px-4 py-4">
          <Skeleton className={cn("h-4", skeletonWidth(i))} />
          <Skeleton className={cn("h-4 w-16")} />
        </div>
      ))}
    </div>
  );
}
