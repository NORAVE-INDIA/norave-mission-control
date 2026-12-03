"use client";

import { useQueryClient } from "@tanstack/react-query";
import { ArrowUpRight, RefreshCw } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { DetailSheet } from "@/components/shared/detail-sheet";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { useGiveBarcode } from "@/features/catalog/api/variant-hooks";
import { errorMessage } from "@/lib/api/client";
import { BARCODE_KIND_LABEL, groupedBarcode } from "@/lib/barcode";
import { formatDateIst } from "@/lib/format";

import { barcodeKeys, useBarcodeHistory } from "../api/hooks";
import type { BarcodeRow } from "../api/schemas";
import { ChangeBarcodeDialog } from "./change-barcode-dialog";

type Props = { row: BarcodeRow | null; onClose: () => void; onDone: (said: string) => void };

/** One size: its barcode now, every code it had before, and the change a person may make. */
export function SizeBarcodeSheet({ row, onClose, onDone }: Props) {
  const { can } = useSession();
  const qc = useQueryClient();
  const history = useBarcodeHistory(row?.variant_id ?? null);
  const give = useGiveBarcode(row?.product_id ?? "");
  const [changing, setChanging] = useState(false);
  const [said, setSaid] = useState("");
  const now = history.data?.items.find((h) => h.status === "active");
  const canAssign = can("barcodes.assign");
  const canChange = can("barcodes.replace");

  return (
    <DetailSheet
      open={!!row}
      onOpenChange={(o) => {
        if (!o) {
          setSaid("");
          onClose();
        }
      }}
      title={row ? `${row.product_name}, ${row.size}` : "Size"}
      description={row?.sku}
      footer={
        row ? (
          <Link href={`/products/${row.product_id}#variants`} className="inline-flex min-h-11 items-center gap-1.5 text-sm text-foreground underline-offset-4 hover:underline sm:min-h-9">
            Open the product
            <ArrowUpRight aria-hidden className="size-4" strokeWidth={1.5} />
          </Link>
        ) : null
      }
    >
      <div className="p-4 sm:p-5">
      {said ? (
        <p role="status" aria-live="polite" className="mb-4 text-sm text-foreground">
          {said}
        </p>
      ) : null}
      {history.isPending ? (
        <div className="grid gap-3" aria-busy aria-label="Loading">
          <Skeleton className="h-6 w-[55%]" />
          <Skeleton className="h-4 w-[40%]" />
          <Skeleton className="h-12 w-full" />
        </div>
      ) : history.error ? (
        <p role="alert" className="text-sm text-danger">
          The codes of this size could not load. Please try again.
        </p>
      ) : (
        <div className="grid gap-6">
          <section aria-labelledby="now-title" className="grid gap-2">
            <h3 id="now-title" className="text-[11px] font-medium tracking-[0.18em] text-muted-foreground uppercase">
              Barcode now
            </h3>
            {now ? (
              <>
                <p className="font-mono text-xl tabular-nums text-foreground">{groupedBarcode(now.code)}</p>
                <p className="text-sm text-muted-foreground">{`${BARCODE_KIND_LABEL[now.kind] ?? now.kind} · given ${formatDateIst(new Date(now.set_at))} by ${now.set_by}`}</p>
                {canChange ? (
                  <Button type="button" variant="outline" className="h-11 w-fit sm:h-9" onClick={() => setChanging(true)}>
                    <RefreshCw aria-hidden strokeWidth={1.5} />
                    Replace or retire
                  </Button>
                ) : (
                  <p className="text-sm text-muted-foreground">Only owners and admins change a barcode once it is set.</p>
                )}
              </>
            ) : (
              <>
                <p className="text-sm text-foreground">No barcode yet.</p>
                {canAssign ? (
                  <Button
                    type="button"
                    className="h-11 w-fit sm:h-9"
                    disabled={give.isPending}
                    onClick={() =>
                      row &&
                      give.mutate(
                        { id: row.variant_id, inhouse: true },
                        {
                          onSuccess: (b) => {
                            void qc.invalidateQueries({ queryKey: barcodeKeys.all });
                            setSaid(`Given the in-house barcode ${groupedBarcode(b.code)}.`);
                          },
                          onError: (e) => setSaid(errorMessage(e)),
                        },
                      )
                    }
                  >
                    {give.isPending ? "Giving" : "Give in-house barcode"}
                  </Button>
                ) : (
                  <p className="text-sm text-muted-foreground">Owners, admins, editors and operations add barcodes.</p>
                )}
              </>
            )}
          </section>
          {history.data && history.data.items.some((h) => h.status === "retired") ? (
            <section aria-labelledby="before-title" className="grid gap-2">
              <h3 id="before-title" className="text-[11px] font-medium tracking-[0.18em] text-muted-foreground uppercase">
                Before
              </h3>
              <ul className="grid divide-y divide-border border-y border-border">
                {history.data.items
                  .filter((h) => h.status === "retired")
                  .map((h) => (
                    <li key={h.code} className="grid gap-0.5 py-2">
                      <span className="font-mono text-sm tabular-nums text-foreground">{groupedBarcode(h.code)}</span>
                      <span className="text-xs text-muted-foreground">{`${h.reason}${h.retired_at ? ` · ${formatDateIst(new Date(h.retired_at))}` : ""}. Scanning it says it was replaced.`}</span>
                    </li>
                  ))}
              </ul>
            </section>
          ) : null}
        </div>
      )}
      </div>
      {row && now ? (
        <ChangeBarcodeDialog
          key={now.code}
          open={changing}
          variantId={row.variant_id}
          current={now.code}
          onClose={() => setChanging(false)}
          onDone={(text) => {
            setChanging(false);
            setSaid(text);
            onDone(text);
          }}
        />
      ) : null}
    </DetailSheet>
  );
}
