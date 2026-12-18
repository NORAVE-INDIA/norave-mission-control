"use client";

import { Printer, ScanBarcode } from "lucide-react";
import { memo, useState } from "react";

import { SortableList } from "@/components/shared/sortable-list";
import { Button } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";

import type { Product, Variant } from "../api/schemas";
import { useGiveInHouseBarcodes, useOrderVariants, useUpdateVariant } from "../api/variant-hooks";
import { BARCODE_READ_ONLY } from "./barcode-cell";
import { PrintLabelsDialog } from "./print-labels-dialog";
import { ScanSizesDialog } from "./scan-sizes-dialog";
import { VariantRow, variantName } from "./variant-row";

type Props = { product: Product; disabled: boolean };

/** The product's variants: active ones in an order that can be changed with Move buttons, archived ones folded away. */
export const VariantsList = memo(function VariantsList({ product, disabled }: Props) {
  const update = useUpdateVariant(product.id);
  const inHouse = useGiveInHouseBarcodes(product.id);
  const { can } = useSession();
  // An archived product takes no barcode (the server refuses it), so its buttons never show.
  const canBarcode = can("barcodes.assign") && !product.deleted_at && product.status !== "archived";
  const order = useOrderVariants(product.id);
  const [shown, setShown] = useState<string[] | null>(null);
  const [problems, setProblems] = useState<Record<string, string>>({});
  const [scanning, setScanning] = useState(false);
  // A new print starts fresh each time it opens.
  const [printing, setPrinting] = useState(0);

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
    <div className="grid grid-cols-1 gap-4">
      {problems.order ? (
        <p role="alert" className="text-sm text-danger">
          {problems.order}
        </p>
      ) : null}
      <BarcodesBar missing={active.filter((v) => !v.barcode).length} printable={active.filter((v) => v.barcode).length} canBarcode={canBarcode} pending={inHouse.isPending} problem={problems.barcodes}
        onScan={() => setScanning(true)}
        onPrint={() => setPrinting((n) => n + 1)}
        onGive={() => {
          setProblems((p) => Object.fromEntries(Object.entries(p).filter(([k]) => k !== "barcodes")));
          inHouse.mutate(undefined, { onError: (e) => setProblems((p) => ({ ...p, barcodes: errorMessage(e) })) });
        }}
      />
      {canBarcode && printing > 0 ? (
        <PrintLabelsDialog key={printing} productId={product.id} productName={product.name} variants={sorted} open onClose={() => setPrinting(0)} />
      ) : null}
      {canBarcode ? (
        <ScanSizesDialog
          productId={product.id}
          sizes={sorted.filter((v) => !v.barcode).map((v) => ({ id: v.id, name: variantName(v) }))}
          open={scanning}
          onClose={() => setScanning(false)}
        />
      ) : null}
      <SortableList items={sorted} getId={(v) => v.id} getLabel={variantName} label="Variants, in display order" disabled={disabled} pending={order.isPending} onReorder={reorder} renderItem={(v) => <VariantRow variant={v} productId={product.id} canBarcode={canBarcode} disabled={disabled} onThreshold={threshold} onStatus={status} problem={problems[v.id]} />} />
      {sorted.length === 0 ? <p className="text-sm text-muted-foreground">Every variant is archived.</p> : null}
      {archived.length > 0 ? (
        <details className="border border-border">
          <summary className="flex min-h-11 cursor-pointer items-center px-4 text-sm font-medium text-foreground">Archived ({archived.length})</summary>
          <ul className="divide-y divide-border border-t border-border">
            {archived.map((v) => (
              <li key={v.id} className="px-4 py-3">
                <VariantRow variant={v} productId={product.id} canBarcode={canBarcode} disabled={disabled} onThreshold={threshold} onStatus={status} problem={problems[v.id]} />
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

const PRINT_READ_ONLY = "Owners, admins, editors and operations print labels.";

type BarcodesBarProps = {
  missing: number;
  printable: number;
  canBarcode: boolean;
  pending: boolean;
  problem?: string;
  onGive: () => void;
  onScan: () => void;
  onPrint: () => void;
};

/**
 * How many sizes still need a barcode, with Scan sizes in order (each size's own label, one after another) and one
 * button that gives each of them an in-house one. Quiet when none do.
 */
function BarcodesBar({ missing, printable, canBarcode, pending, problem, onGive, onScan, onPrint }: BarcodesBarProps) {
  if (missing === 0 && printable === 0) return null;
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 border border-border px-4 py-3">
      <p className="text-sm text-foreground">
        {missing > 0 ? `${missing} ${missing === 1 ? "size has" : "sizes have"} no barcode yet.` : "Every size has a barcode."}
        {canBarcode ? null : <span className="text-muted-foreground"> {missing > 0 ? BARCODE_READ_ONLY : PRINT_READ_ONLY}</span>}
      </p>
      {canBarcode ? (
        <div className="flex flex-wrap gap-2">
          {missing > 0 ? (
            <>
              <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={pending} onClick={onScan}>
                <ScanBarcode aria-hidden strokeWidth={1.5} />
                Scan sizes in order
              </Button>
              <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={pending} onClick={onGive}>
                {pending ? "Giving" : missing === 1 ? "Give in-house barcode" : "Give in-house barcodes to all"}
              </Button>
            </>
          ) : null}
          {printable > 0 ? (
            <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={pending} onClick={onPrint}>
              <Printer aria-hidden strokeWidth={1.5} />
              Print labels
            </Button>
          ) : null}
        </div>
      ) : null}
      {problem ? (
        <p role="alert" className="w-full text-xs text-danger">
          {problem}
        </p>
      ) : null}
    </div>
  );
}

