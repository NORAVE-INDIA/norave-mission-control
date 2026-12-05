"use client";

import { Ban, Barcode, ScanBarcode } from "lucide-react";
import { useId, useState } from "react";

import { BarcodeScanner } from "@/components/shared/barcode-scanner";
import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";
import { groupedBarcode, readBarcode } from "@/lib/barcode";

import { useChangeBarcode } from "../api/hooks";
import { CHANGE_REASONS, type ChangeReason } from "../api/schemas";

type Next = "inhouse" | "code" | "retire";
const NEXT = [
  { value: "inhouse", label: "New in-house", icon: Barcode },
  { value: "code", label: "A GS1 code", icon: ScanBarcode },
  { value: "retire", label: "None", icon: Ban },
] as const;

type Props = { open: boolean; variantId: string; current: string; onClose: () => void; onDone: (said: string) => void };

/**
 * Replace or retire a size's barcode (owners and admins). Asks why, the last 4 digits of the code now (so the change is
 * never made on the wrong row) and what comes next; the server then asks for a fresh confirmation before it saves.
 */
export function ChangeBarcodeDialog({ open, variantId, current, onClose, onDone }: Props) {
  const change = useChangeBarcode();
  const id = useId();
  const [reason, setReason] = useState<ChangeReason>("moved_to_gs1");
  const [note, setNote] = useState("");
  const [last4, setLast4] = useState("");
  const [next, setNext] = useState<Next>("code");
  const [code, setCode] = useState("");
  const [scanning, setScanning] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const typed = readBarcode(code);

  const submit = () => {
    const bad: Record<string, string> = {};
    if (!/^\d{4}$/.test(last4)) bad.last4 = "Type the last 4 digits of the barcode now.";
    if (reason === "other" && !note.trim()) bad.note = "Say why the barcode changes.";
    if (next === "code" && typed.problem) bad.code = typed.problem;
    setErrors(bad);
    if (Object.keys(bad).length) return;
    change.mutate(
      { variantId, body: { reason, note: note.trim(), last4, code: next === "code" ? typed.code : "", inhouse: next === "inhouse", retire: next === "retire" } },
      {
        onSuccess: (b) => onDone(next === "retire" ? `The barcode ${groupedBarcode(current)} is retired. This size has none now.` : `The barcode is now ${groupedBarcode(b.code)}. Reprint this size's labels.`),
        onError: (e) => {
          if (e instanceof ApiError && e.fields) setErrors(e.fields);
        },
      },
    );
  };

  return (
    <>
      <FormModal
        open={open && !scanning}
        onOpenChange={(o) => !o && !change.isPending && onClose()}
        title="Replace or retire this barcode"
        description={`The barcode now is ${groupedBarcode(current)}. It keeps scanning as replaced and is never given again.`}
        submitLabel={next === "retire" ? "Retire barcode" : "Replace barcode"}
        savingLabel="Saving"
        destructive={next === "retire"}
        pending={change.isPending}
        error={change.error && !(change.error instanceof ApiError && change.error.fields) ? errorMessage(change.error) : null}
        onSubmit={submit}
      >
        <FormField id={`${id}-reason`} label="Why">
          <PxSelect id={`${id}-reason`} label="Why the barcode changes" value={reason} items={CHANGE_REASONS} onChange={(v) => setReason(v as ChangeReason)} disabled={change.isPending} />
        </FormField>
        <FormField id={`${id}-note`} label={reason === "other" ? "Say why" : "Note (optional)"} error={errors.note}>
          <Input {...fieldProps(`${id}-note`, errors.note)} value={note} maxLength={200} disabled={change.isPending} onChange={(e) => setNote(e.target.value)} />
        </FormField>
        <FormField id={`${id}-next`} label="New barcode">
          <ChoiceToggle label="New barcode" options={NEXT} value={next} onChange={setNext} disabled={change.isPending} className="grid-cols-1 sm:grid-cols-3" />
        </FormField>
        {next === "code" ? (
          <FormField id={`${id}-code`} label="GS1 code" error={errors.code} hint="Type it, or scan the label.">
            <div className="flex gap-2">
              <Input {...fieldProps(`${id}-code`, errors.code, true)} value={code} inputMode="numeric" disabled={change.isPending} onChange={(e) => setCode(e.target.value)} />
              <Button type="button" variant="outline" size="icon" className="size-11 shrink-0 sm:size-9" aria-label="Scan the new barcode" onClick={() => setScanning(true)}>
                <ScanBarcode aria-hidden strokeWidth={1.5} />
              </Button>
            </div>
          </FormField>
        ) : null}
        <FormField id={`${id}-last4`} label="Last 4 digits of the barcode now" error={errors.last4} hint="So the change is never made on the wrong size.">
          <Input
            {...fieldProps(`${id}-last4`, errors.last4, true)}
            value={last4}
            inputMode="numeric"
            maxLength={4}
            autoComplete="off"
            disabled={change.isPending}
            onChange={(e) => setLast4(e.target.value.replace(/\D/g, ""))}
            className="w-32 font-mono tabular-nums"
          />
        </FormField>
      </FormModal>
      <BarcodeScanner
        open={scanning}
        title="Scan the new barcode"
        onClose={() => setScanning(false)}
        onRead={(c) => {
          setScanning(false);
          setCode(c);
        }}
      />
    </>
  );
}
