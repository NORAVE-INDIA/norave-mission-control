"use client";

import { Plus, Shirt, Sparkles } from "lucide-react";
import Link from "next/link";
import { memo, useCallback, useMemo, useState } from "react";
import { useController, useFormContext } from "react-hook-form";

import { Reveal } from "@/components/shared/reveal";
import { SortableList } from "@/components/shared/sortable-list";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { cn } from "@/lib/utils";

import { type PieceIdea, useAiReady, usePieceIdeas } from "../api/ai";
import type { Product } from "../api/schemas";
import type { ProductFormValues } from "../lib/product-form";
import { AddProductsDialog } from "./add-products-dialog";
import { EditorSection } from "./editor-section";
import { PieceIdeasPanel } from "./piece-ideas";
import { ProductThumb } from "./product-row-parts";

/** The most pieces worn with one product; the server keeps the same. */
export const MAX_PAIRS = 4;
const BUTTON = "h-11 gap-2 px-4 sm:h-9";

/** What a pick shows. A piece added here shows its photo once saved. */
type Pick = { id: string; name: string; imageUrl: string | null; onStore: boolean };

/** The ids kept in the form, in order. */
export const idsOf = (value: string) => (value ? value.split(",") : []);

type RowProps = { pick: Pick; editable: boolean; onRemove: (id: string) => void };

const PickRow = memo(function PickRow({ pick, editable, onRemove }: RowProps) {
  return (
    <div className={cn("flex min-w-0 items-center gap-3", !pick.onStore && "opacity-60")}>
      <ProductThumb url={pick.imageUrl} />
      <Link href={`/products/${pick.id}`} className="flex min-h-11 min-w-0 flex-1 items-center truncate text-sm font-medium text-foreground underline-offset-4 hover:underline focus-visible:underline">
        {pick.name}
      </Link>
      {pick.onStore ? null : <Badge variant="outline">Not on the store now</Badge>}
      {editable ? (
        <Button type="button" variant="outline" className="h-11 shrink-0 px-3 sm:h-9" aria-label={`Remove ${pick.name}`} onClick={() => onRemove(pick.id)}>
          Remove
        </Button>
      ) : null}
    </div>
  );
});

/**
 * Wear it with (U4): up to four pieces shown under this one on the store, in order. Added from the product list or
 * from the AI's ideas, which come only when asked and are added one tap at a time. Saved with the product and live
 * once published.
 */
export function WearWithSection({ product, disabled }: { product: Product; disabled: boolean }) {
  const { can } = useSession();
  const canManage = can("catalog.manage");
  const { control } = useFormContext<ProductFormValues>();
  const { field, fieldState } = useController({ control, name: "pairs" });
  const ids = useMemo(() => idsOf(field.value), [field.value]);
  // Pieces added here, until the saved product names them itself.
  const [added, setAdded] = useState<Record<string, Pick>>({});
  const known = useMemo(() => {
    const out: Record<string, Pick> = { ...added };
    for (const p of product.pairs) out[p.product_id] = { id: p.product_id, name: p.name, imageUrl: p.image_url ?? null, onStore: p.on_store };
    return out;
  }, [added, product.pairs]);
  const picks = ids.map((id) => known[id]).filter((p): p is Pick => !!p);
  const full = ids.length >= MAX_PAIRS;
  const [adding, setAdding] = useState(false);
  const ready = useAiReady(canManage && !disabled).data?.ready ?? false;
  const ask = usePieceIdeas(`/products/${encodeURIComponent(product.id)}/pair-ideas`);
  const ideas = (ask.data?.ideas ?? []).filter((i) => !ids.includes(i.product_id));

  const set = useCallback((next: string[]) => field.onChange(next.join(",")), [field]);
  const remember = (more: Pick[]) => setAdded((a) => ({ ...a, ...Object.fromEntries(more.map((p) => [p.id, p])) }));
  const onRemove = useCallback((id: string) => set(ids.filter((x) => x !== id)), [ids, set]);
  const onIdea = (idea: PieceIdea) => {
    remember([{ id: idea.product_id, name: idea.name, imageUrl: null, onStore: true }]);
    set([...ids, idea.product_id]);
  };
  const editable = canManage && !disabled;

  return (
    <EditorSection id="pairs" title="Wear it with" description="Up to four pieces shown under this one on the store. Saved with the product and live once published.">
      <div className="grid gap-4">
        <Reveal show={picks.length > 0}>
          <SortableList
            items={picks}
            getId={(p) => p.id}
            getLabel={(p) => p.name}
            label="Pieces to wear with it, in order"
            readOnly={!editable}
            draggable
            onReorder={set}
            renderItem={(p) => <PickRow pick={p} editable={editable} onRemove={onRemove} />}
          />
        </Reveal>
        <Reveal show={picks.length === 0}>
          <p className="flex items-center gap-2 py-2 text-sm text-muted-foreground">
            <Shirt aria-hidden strokeWidth={1.5} className="size-4" />
            Nothing picked yet, so this part stays off the product page.
          </p>
        </Reveal>
        <Reveal show={!!fieldState.error?.message}>
          <p role="alert" className="text-sm text-danger">
            {fieldState.error?.message}
          </p>
        </Reveal>
        {editable ? (
          <div className="flex flex-wrap items-center gap-2 border-t border-border pt-4">
            <Button type="button" variant="outline" className={BUTTON} disabled={full} onClick={() => setAdding(true)}>
              <Plus aria-hidden strokeWidth={1.5} className="size-4" />
              Add pieces
            </Button>
            {ready ? (
              <Button type="button" variant="outline" className={BUTTON} disabled={full || ask.isPending} onClick={() => ask.mutate(ids)}>
                <Sparkles aria-hidden strokeWidth={1.5} className="size-4" />
                {ask.isPending ? "Suggesting" : ask.data ? "Suggest again" : "Suggest with AI"}
              </Button>
            ) : null}
            <span className="text-xs text-muted-foreground tabular-nums">{`${ids.length} of ${MAX_PAIRS}`}</span>
          </div>
        ) : (
          <p className="text-xs text-muted-foreground">{canManage ? "Picks can be changed once the product can be edited." : "Only owners, admins and editors change products."}</p>
        )}
        <Reveal show={full && editable}>
          <p className="text-xs text-muted-foreground">{`It holds ${MAX_PAIRS}. Remove one to add another.`}</p>
        </Reveal>
        {editable ? <PieceIdeasPanel pending={ask.isPending} error={ask.error} ideas={ask.data ? ideas : undefined} full={full} onAdd={onIdea} onAgain={() => ask.mutate(ids)} note="Ideas from AI, from the pieces on the store. Add the ones that fit, then save." /> : null}
      </div>
      <AddProductsDialog
        open={adding}
        onOpenChange={setAdding}
        exclude={[product.id, ...ids]}
        max={MAX_PAIRS + 1}
        title="Wear it with"
        description="Tick the pieces to show under this one on the store. They go at the end, in the order you tick them."
        alreadyText="Already picked, or this piece itself"
        onPick={(newIds, products) => {
          remember(products.map((p) => ({ id: p.id, name: p.name, imageUrl: p.image_url ?? null, onStore: p.status === "active" })));
          set([...ids, ...newIds]);
        }}
      />
    </EditorSection>
  );
}
