"use client";

import { Minus } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { BarcodeScanner } from "@/components/shared/barcode-scanner";
import { Button } from "@/components/ui/button";
import { lookupBarcode } from "@/features/catalog/lib/find-barcode";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import type { BatchSize } from "../api/schemas";
import { sizeLabel } from "../lib/batch";

type Props = {
  sizes: BatchSize[];
  counts: number[];
  /** The form still holds its reserved numbers, so the first scan starts every size from 0. */
  fresh: boolean;
  open: boolean;
  onClose: () => void;
  /** One more good piece of the size at this place in the list; answers its new count. */
  onCount: (index: number) => number;
  /** One fewer of that size, for a piece counted twice; answers its new count. */
  onTakeOff: (index: number) => number;
};

/** Which size of the batch a scanned piece is, or -1 when it is not one of them. */
export function arrivalIndex(sizes: readonly BatchSize[], variantId: string): number {
  return sizes.findIndex((s) => s.variant_id === variantId);
}

/**
 * Count arrival by scanning (S17): the camera stays open and each good piece scanned adds one to its size in the
 * arrival form. A piece of another product, or a code Mission Control does not know, is named and not counted.
 */
export function ArrivalScan({ sizes, counts, fresh, open, onClose, onCount, onTakeOff }: Props) {
  const [said, setSaid] = useState<{ text: string; bad: boolean; n: number } | null>(null);
  // A lookup started while scanning still counts after the scanner closes (the form is still open); only one that
  // answers after the whole form is gone is ignored.
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  const total = counts.reduce((n, c) => n + c, 0);
  const say = (text: string, bad: boolean) => setSaid((p) => ({ text, bad, n: (p?.n ?? 0) + 1 }));

  const read = async (code: string) => {
    try {
      const b = await lookupBarcode(code);
      if (!alive.current) return;
      const i = arrivalIndex(sizes, b.variant_id);
      if (i < 0) {
        say(`This is ${b.product_name}, which is not in this batch. It was not counted.`, true);
        return;
      }
      const now = onCount(i);
      say(`${sizeLabel(sizes[i].size, sizes[i].colour)}: ${now} counted`, false);
    } catch (e) {
      if (!alive.current) return;
      const missing = e instanceof ApiError && e.status === 404;
      say(missing ? "This barcode is not in Mission Control. It was not counted." : errorMessage(e), true);
    }
  };

  return (
    <BarcodeScanner
      open={open}
      onClose={() => {
        setSaid(null);
        onClose();
      }}
      onRead={(code) => void read(code)}
      title="Count arrival"
      description="Hold each good piece to the camera. The counts fill the arrival form; nothing is saved until Save arrival."
    >
      <div className="grid gap-2 border-t border-border pt-3">
        {/* A log, apart from the camera's own status line, so each count is read out once. */}
        <p key={said?.n} role="log" aria-live="polite" className={cn("min-h-5 text-sm", said?.bad ? "text-danger" : "text-foreground")}>
          {said?.text ?? (fresh ? "Counting starts at 0 for every size." : "")}
        </p>
        <ul className="grid gap-1 text-sm">
          {sizes.map((s, i) => (
            <li key={s.variant_id} className="flex items-center justify-between gap-3">
              <span className="text-foreground">{sizeLabel(s.size, s.colour)}</span>
              <span className="flex items-center gap-2">
                <span className="tabular-nums text-muted-foreground">{counts[i] ?? 0}</span>
                <Button
                  type="button"
                  variant="outline"
                  size="icon"
                  className="size-11 sm:size-8"
                  aria-label={`Take one ${sizeLabel(s.size, s.colour)} off`}
                  disabled={(counts[i] ?? 0) === 0}
                  onClick={() => say(`${sizeLabel(s.size, s.colour)}: ${onTakeOff(i)} counted`, false)}
                >
                  <Minus aria-hidden strokeWidth={1.5} />
                </Button>
              </span>
            </li>
          ))}
        </ul>
        <p className="text-xs text-muted-foreground">{total === 1 ? "1 piece counted" : `${total} pieces counted`}</p>
      </div>
    </BarcodeScanner>
  );
}
