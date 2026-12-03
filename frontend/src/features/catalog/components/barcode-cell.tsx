"use client";

import { Lock, ScanBarcode } from "lucide-react";
import { memo, useId, useState } from "react";

import { BarcodeScanner } from "@/components/shared/barcode-scanner";
import { CopyButton } from "@/components/shared/copy-button";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { errorMessage } from "@/lib/api/client";
import { BARCODE_KIND_LABEL, groupedBarcode, readBarcode } from "@/lib/barcode";

import type { Variant } from "../api/schemas";
import { useGiveBarcode } from "../api/variant-hooks";

export const BARCODE_READ_ONLY = "Owners, admins, editors and operations add barcodes.";

type Props = { productId: string; variant: Variant; canGive: boolean };

/**
 * A size's barcode, beside its SKU (S17a). Set: the digits with a lock, the kind and Copy, never editable again.
 * Empty: a box to type the number under the stripes, checked as it is typed, or Make in-house for a number Mission
 * Control makes. The camera button scans the label into the box (S17b).
 */
export const BarcodeCell = memo(function BarcodeCell({ productId, variant, canGive }: Props) {
  const id = useId();
  const give = useGiveBarcode(productId);
  const [text, setText] = useState("");
  const [problem, setProblem] = useState("");
  // Which button is working, so only that one says so.
  const [doing, setDoing] = useState<"code" | "inhouse" | null>(null);
  const [scanning, setScanning] = useState(false);
  const b = variant.barcode;

  if (b) {
    return (
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
        <span className="tracking-label text-[0.65rem] uppercase text-muted-foreground">Barcode</span>
        <Lock aria-hidden className="size-3.5 shrink-0 text-muted-foreground" strokeWidth={1.5} />
        <code className="font-mono text-sm text-foreground tabular-nums" aria-label={`Barcode ${b.code}, locked`}>
          {groupedBarcode(b.code)}
        </code>
        <span className="text-xs text-muted-foreground">{BARCODE_KIND_LABEL[b.kind] ?? b.kind}</span>
        <CopyButton value={b.code} label="Copy" variant="ghost" className="h-9 shrink-0 px-2 text-xs" />
      </div>
    );
  }
  if (!canGive || variant.status !== "active") {
    return (
      <p className="text-xs text-muted-foreground">
        No barcode yet.{canGive ? "" : ` ${BARCODE_READ_ONLY}`}
      </p>
    );
  }

  const check = readBarcode(text);
  // A wrong last digit is said as soon as the number is long enough; a short one waits until Save.
  const typo = text.replace(/\D/g, "").length >= 12 && check.problem ? check.problem : "";
  const shown = problem || typo;
  const save = (body: { code?: string; inhouse?: boolean }) => {
    setProblem("");
    setDoing(body.inhouse ? "inhouse" : "code");
    give.mutate(
      { id: variant.id, ...body },
      { onSuccess: () => setText(""), onError: (e) => setProblem(errorMessage(e)), onSettled: () => setDoing(null) },
    );
  };

  return (
    <form
      className="flex min-w-0 flex-col gap-1.5"
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        if (check.problem) setProblem(check.problem);
        else save({ code: check.code });
      }}
    >
      <label htmlFor={id} className="tracking-label text-[0.65rem] uppercase text-muted-foreground">
        Barcode
      </label>
      <div className="flex flex-wrap items-center gap-2">
        <Input
          id={id}
          value={text}
          onChange={(e) => {
            setText(e.target.value);
            setProblem("");
          }}
          inputMode="numeric"
          autoComplete="off"
          placeholder="13 digits"
          disabled={give.isPending}
          aria-invalid={shown ? true : undefined}
          aria-describedby={`${id}-note`}
          className="h-11 w-52 font-mono text-base tabular-nums placeholder:font-sans sm:h-9 sm:text-sm"
        />
        <Button type="button" variant="outline" size="icon" aria-label="Scan barcode" className="size-11 sm:size-9" disabled={give.isPending} onClick={() => setScanning(true)}>
          <ScanBarcode aria-hidden strokeWidth={1.5} />
        </Button>
        <Button type="submit" variant="outline" className="h-11 px-3 sm:h-9" disabled={give.isPending || text.trim() === ""}>
          {doing === "code" ? "Saving" : "Save"}
        </Button>
        <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" disabled={give.isPending} onClick={() => save({ inhouse: true })}>
          {doing === "inhouse" ? "Making" : "Make in-house"}
        </Button>
      </div>
      {/* A scan fills the box and closes; the number is saved only with Save, since a barcode is locked once saved. */}
      <BarcodeScanner
        open={scanning}
        onClose={() => setScanning(false)}
        title={`Scan the barcode for ${variant.size || variant.colour ? [variant.size, variant.colour].filter(Boolean).join(" ") : "this size"}`}
        onRead={(code) => {
          setText(code);
          setProblem("");
          setScanning(false);
        }}
      />
      <p id={`${id}-note`} role={shown ? "alert" : undefined} className={shown ? "text-xs text-danger" : "text-xs text-muted-foreground"}>
        {shown || "Scan or type the number on the label, or let Mission Control make one. Locked once saved."}
      </p>
    </form>
  );
});
