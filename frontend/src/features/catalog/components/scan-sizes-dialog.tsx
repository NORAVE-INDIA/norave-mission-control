"use client";

import { Undo2 } from "lucide-react";
import { useState } from "react";

import { BarcodeScanner } from "@/components/shared/barcode-scanner";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";

import { useGiveBarcodes } from "../api/variant-hooks";
import { addRead, nextSize, type ScanRead, type ScanSize } from "../lib/scan-sizes";

type Props = { productId: string; sizes: ScanSize[]; open: boolean; onClose: () => void };

/**
 * Scan sizes in order (S17a): the camera stays open and each good read fills the next size with no barcode, top to
 * bottom. Undo last takes back the latest read. Nothing is saved until Save barcodes, which saves every read in one go.
 */
export function ScanSizesDialog({ productId, sizes, open, onClose }: Props) {
  const save = useGiveBarcodes(productId);
  const [reads, setReads] = useState<ScanRead[]>([]);
  const [said, setSaid] = useState("");
  const [problem, setProblem] = useState("");
  const next = nextSize(sizes, reads);

  const close = () => {
    if (save.isPending) return;
    setReads([]);
    setSaid("");
    setProblem("");
    onClose();
  };
  const onRead = (code: string) => {
    const out = addRead(sizes, reads, code);
    setReads(out.reads);
    setSaid(out.said);
    setProblem("");
    if (out.filled) navigator.vibrate?.(60);
  };
  const onSave = () => {
    setProblem("");
    save.mutate(
      reads.map((r) => ({ variant_id: r.id, code: r.code })),
      { onSuccess: close, onError: (e) => setProblem(errorMessage(e)) },
    );
  };

  return (
    <BarcodeScanner
      open={open}
      onClose={close}
      onRead={onRead}
      title="Scan sizes in order"
      description="Hold each size's piece to the camera, top to bottom. Nothing is saved until Save barcodes."
      reading={next !== null}
    >
      <div className="grid gap-3 border-t border-border pt-3">
        <p className="font-display text-2xl text-foreground" aria-live="polite">
          {next ? `Now: ${next.name}` : "Every size is read"}
        </p>
        {next ? null : <p className="text-sm text-muted-foreground">The camera is off. Save the barcodes, or Undo last to scan a size again.</p>}
        <p className="text-xs text-muted-foreground">
          {reads.length} of {sizes.length} read{said ? `. ${said}` : ""}
        </p>
        {reads.length > 0 ? (
          <ul className="grid gap-1 text-sm">
            {reads.map((r) => (
              <li key={r.id} className="flex justify-between gap-3">
                <span className="text-foreground">{r.name}</span>
                <span className="font-mono tabular-nums text-muted-foreground">{r.code}</span>
              </li>
            ))}
          </ul>
        ) : null}
        {problem ? (
          <p role="alert" className="text-sm text-danger">
            {problem}
          </p>
        ) : null}
        <div className="flex flex-wrap justify-end gap-2">
          <Button
            type="button"
            variant="outline"
            className="h-11 px-3 sm:h-9"
            disabled={reads.length === 0 || save.isPending}
            onClick={() => {
              setReads(reads.slice(0, -1));
              setSaid("");
            }}
          >
            <Undo2 aria-hidden strokeWidth={1.5} />
            Undo last
          </Button>
          <Button type="button" className="h-11 px-4 sm:h-9" disabled={reads.length === 0 || save.isPending} onClick={onSave}>
            {save.isPending ? "Saving" : "Save barcodes"}
          </Button>
        </div>
      </div>
    </BarcodeScanner>
  );
}
