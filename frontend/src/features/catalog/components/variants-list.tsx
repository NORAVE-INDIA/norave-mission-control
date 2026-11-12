"use client";

import { memo, useState } from "react";

import { SortableList } from "@/components/shared/sortable-list";
import { errorMessage } from "@/lib/api/client";

import type { Product, Variant } from "../api/schemas";
import { useOrderVariants, useUpdateVariant } from "../api/variant-hooks";
import { VariantRow, variantName } from "./variant-row";

type Props = { product: Product; disabled: boolean };

/** The product's variants: active ones in an order that can be changed with Move buttons, archived ones folded away. */
export const VariantsList = memo(function VariantsList({ product, disabled }: Props) {
  const update = useUpdateVariant(product.id);
  const order = useOrderVariants(product.id);
  const [shown, setShown] = useState<string[] | null>(null);
  const [problems, setProblems] = useState<Record<string, string>>({});

  const active = product.variants.filter((v) => v.status === "active");
  const archived = product.variants.filter((v) => v.status === "archived");
  const sorted = shown ? shown.map((id) => active.find((v) => v.id === id)).filter((v): v is Variant => v !== undefined) : active;

  const threshold = (id: string, value: number) => update.mutateAsync({ id, low_stock_threshold: value });
  const status = (id: string, next: "active" | "archived") => {
    setProblems((p) => Object.fromEntries(Object.entries(p).filter(([k]) => k !== id)));
    update.mutate({ id, status: next }, { onError: (e) => setProblems((p) => ({ ...p, [id]: errorMessage(e) })) });
  };
  const reorder = (ids: string[]) => {
    setShown(ids);
    order.mutate(ids, { onError: (e) => setProblems((p) => ({ ...p, order: `The order was not saved. ${errorMessage(e)}` })), onSettled: () => setShown(null) });
  };

  if (product.variants.length === 0) return <p className="py-4 text-sm text-muted-foreground">No variants yet. Choose sizes and colours above, then create them.</p>;

  return (
    <div className="grid gap-4">
      {problems.order ? (
        <p role="alert" className="text-sm text-danger">
          {problems.order}
        </p>
      ) : null}
      <SortableList items={sorted} getId={(v) => v.id} getLabel={variantName} label="Variants, in display order" disabled={disabled} pending={order.isPending} onReorder={reorder} renderItem={(v) => <VariantRow variant={v} disabled={disabled} onThreshold={threshold} onStatus={status} problem={problems[v.id]} />} />
      {sorted.length === 0 ? <p className="text-sm text-muted-foreground">Every variant is archived.</p> : null}
      {archived.length > 0 ? (
        <details className="border border-border">
          <summary className="flex min-h-11 cursor-pointer items-center px-4 text-sm font-medium text-foreground">Archived ({archived.length})</summary>
          <ul className="divide-y divide-border border-t border-border">
            {archived.map((v) => (
              <li key={v.id} className="px-4 py-3">
                <VariantRow variant={v} disabled={disabled} onThreshold={threshold} onStatus={status} problem={problems[v.id]} />
              </li>
            ))}
          </ul>
          <p className="border-t border-border px-4 py-3 text-xs text-muted-foreground">To fix a SKU, archive this variant and add a new one. An archived SKU stays taken.</p>
        </details>
      ) : (
        <p className="text-xs text-muted-foreground">To fix a SKU, archive this variant and add a new one.</p>
      )}
    </div>
  );
});
