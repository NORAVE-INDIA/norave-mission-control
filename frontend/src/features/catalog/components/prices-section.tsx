"use client";

import { Tag } from "lucide-react";
import { memo, useMemo, useState } from "react";

import { EntityTable, type Column } from "@/components/shared/entity-table";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { formatDateTime } from "@/lib/format";
import { formatPaise } from "@/lib/money";

import type { Product, Variant } from "../api/schemas";
import { SWITCH_NOTE, type PriceKind } from "../lib/price-rules";
import { EditorSection } from "./editor-section";
import { PriceActionDialog, type PriceAction } from "./price-action-dialog";
import { PriceDialog } from "./price-dialog";
import { PriceHistorySheet } from "./price-history-sheet";
import { variantName } from "./variant-row";

type Props = { product: Product; /** The person has price.change. */ canPrice: boolean; /** The product can be edited (a draft, not deleted). */ editable: boolean };

const NO_RIGHTS = "Only owners and admins change prices";

function Next({ v, live }: { v: Variant; live: boolean }) {
  if (!v.next_change) return <span className="text-sm text-muted-foreground">None</span>;
  const price = `${formatPaise(v.next_change.price_paise)}${v.next_change.kind === "sale" ? " sale" : ""}`;
  return (
    <span className="text-sm text-foreground tabular-nums">
      {live ? `${price}. Switches on at ${formatDateTime(new Date(v.next_change.starts_at))}, ${SWITCH_NOTE}` : `${price} from ${formatDateTime(new Date(v.next_change.starts_at))}`}
    </span>
  );
}

type RowActionsProps = { v: Variant; canAct: boolean; onHistory: (v: Variant) => void; onAction: (kind: PriceAction["kind"], v: Variant) => void };

const RowActions = memo(function RowActions({ v, canAct, onHistory, onAction }: RowActionsProps) {
  return (
    <div className="flex flex-wrap gap-2">
      <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" onClick={() => onHistory(v)}>
        History
      </Button>
      {canAct && v.price?.kind === "sale" ? (
        <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" onClick={() => onAction("end-sale", v)}>
          End sale now
        </Button>
      ) : null}
      {canAct && v.next_change ? (
        <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" onClick={() => onAction("cancel", v)}>
          Cancel scheduled change
        </Button>
      ) : null}
    </div>
  );
});

/** Current price, MRP and next change for each variant, with Set price, Start a sale, End sale, Cancel and History. */
export const PricesSection = memo(function PricesSection({ product, canPrice, editable }: Props) {
  const [dialog, setDialog] = useState<PriceKind | null>(null);
  const [history, setHistory] = useState<{ id: string; label: string } | null>(null);
  const [action, setAction] = useState<PriceAction | null>(null);
  const [notice, showNotice] = useTransientMessage(6000);
  const variants = useMemo(() => product.variants.filter((v) => v.status === "active"), [product.variants]);
  const canAct = canPrice && editable;
  const live = product.status === "active";

  const columns = useMemo<Column<Variant>[]>(
    () => [
      { id: "variant", header: "Variant", cell: (v) => <div><p className="text-sm font-medium text-foreground">{variantName(v)}</p><p className="font-mono text-xs text-muted-foreground">{v.sku}</p></div> },
      {
        id: "price",
        header: "Price",
        cell: (v) => (
          <span className="flex flex-wrap items-center gap-2 text-sm text-foreground tabular-nums">
            {v.price ? formatPaise(v.price.price_paise) : <span className="text-muted-foreground">No price yet</span>}
            {v.price?.kind === "sale" ? <Badge variant="outline">Sale</Badge> : null}
          </span>
        ),
      },
      { id: "mrp", header: "MRP", cell: (v) => <span className="text-sm text-muted-foreground tabular-nums">{v.price ? formatPaise(v.price.mrp_paise) : "None"}</span> },
      { id: "next", header: "Next change", cell: (v) => <Next v={v} live={live} /> },
      { id: "actions", header: "Actions", cell: (v) => <RowActions v={v} canAct={canAct} onHistory={(x) => setHistory({ id: x.id, label: `${variantName(x)} (${x.sku})` })} onAction={(kind, x) => setAction({ kind, productId: product.id, variant: { id: x.id, label: variantName(x) } })} /> },
    ],
    [canAct, product.id, live],
  );

  const cards = (v: Variant) => (
    <div className="flex flex-col gap-2">
      <div className="flex items-start justify-between gap-3">
        <div>
          <p className="text-sm font-medium text-foreground">{variantName(v)}</p>
          <p className="font-mono text-xs text-muted-foreground">{v.sku}</p>
        </div>
        <span className="flex items-center gap-2 text-sm text-foreground tabular-nums">
          {v.price ? formatPaise(v.price.price_paise) : <span className="text-muted-foreground">No price yet</span>}
          {v.price?.kind === "sale" ? <Badge variant="outline">Sale</Badge> : null}
        </span>
      </div>
      <p className="text-xs text-muted-foreground tabular-nums">MRP {v.price ? formatPaise(v.price.mrp_paise) : "none"}</p>
      <p className="text-xs text-muted-foreground">
        Next change: <Next v={v} live={live} />
      </p>
      <RowActions v={v} canAct={canAct} onHistory={(x) => setHistory({ id: x.id, label: `${variantName(x)} (${x.sku})` })} onAction={(kind, x) => setAction({ kind, productId: product.id, variant: { id: x.id, label: variantName(x) } })} />
    </div>
  );

  return (
    <EditorSection
      id="prices"
      title="Prices"
      description={live ? `Prices include GST. A price that starts now is live at once. A later one switches on at its start time, ${SWITCH_NOTE}.` : "Prices include GST. A schedule or a sale takes effect when you publish."}
      action={
        <div className="flex flex-wrap gap-2">
          <Button type="button" className="h-11 px-3 sm:h-9" disabled={!canAct || variants.length === 0} onClick={() => setDialog("regular")}>
            Set price
          </Button>
          <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={!canAct || variants.length === 0} onClick={() => setDialog("sale")}>
            <Tag aria-hidden strokeWidth={1.5} />
            Start a sale
          </Button>
        </div>
      }
    >
      <div className="grid grid-cols-1 gap-3">
        {!canPrice ? <p className="text-sm text-muted-foreground">{NO_RIGHTS}.</p> : null}
        <p role="status" aria-live="polite" className={notice ? "border border-border bg-surface px-4 py-3 text-sm text-foreground" : "sr-only"}>
          {notice}
        </p>
        {variants.length === 0 ? (
          <p className="py-4 text-sm text-muted-foreground">Create variants first. Prices belong to variants.</p>
        ) : (
          <div className="border border-border">
            <EntityTable wide label="Prices by variant" columns={columns} rows={variants} rowKey={(v) => v.id} renderCard={cards} />
          </div>
        )}
      </div>
      <PriceDialog product={product} kind={dialog} onClose={() => setDialog(null)} onDone={showNotice} />
      <PriceActionDialog action={action} onClose={() => setAction(null)} onDone={showNotice} />
      <PriceHistorySheet variant={history} onClose={() => setHistory(null)} />
    </EditorSection>
  );
});
