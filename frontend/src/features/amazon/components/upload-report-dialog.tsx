"use client";

import { useId, useState } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { errorMessage } from "@/lib/api/client";

import { useUploadReport } from "../api/hooks";

const MAX_BYTES = 1_000_000;

/** Upload the "All Listings Report" from Seller Central and compare it with the store. */
export function UploadReportDialog({ open, onOpenChange, onDone }: { open: boolean; onOpenChange: (o: boolean) => void; onDone: (differing: number) => void }) {
  const id = useId();
  const [file, setFile] = useState<File | null>(null);
  const upload = useUploadReport();
  const tooBig = file !== null && file.size > MAX_BYTES;
  const fileError = tooBig ? "The file is larger than 1 MB." : undefined;

  const close = (o: boolean) => {
    if (upload.isPending) return;
    if (!o) {
      setFile(null);
      upload.reset();
    }
    onOpenChange(o);
  };

  return (
    <FormModal
      open={open}
      onOpenChange={close}
      title="Upload the Amazon listings report"
      description="Mission Control compares every size on the store with the same SKU in the report. Nothing on Amazon changes."
      submitLabel="Upload and compare"
      savingLabel="Comparing"
      pending={upload.isPending}
      submitDisabled={!file || tooBig}
      error={upload.error ? errorMessage(upload.error) : null}
      onSubmit={() => file && upload.mutate(file, { onSuccess: (c) => { setFile(null); onOpenChange(false); onDone(c.differing); } })}
    >
      <ol className="mb-4 list-decimal space-y-1 pl-5 text-sm text-muted-foreground">
        <li>In Seller Central open Inventory, then Inventory Reports.</li>
        <li>Request the All Listings Report and download it when it is ready.</li>
        <li>Choose that file here. A CSV with columns like SKU, Price and MRP works too.</li>
      </ol>
      <FormField id={id} label="Report file" error={fileError} hint="A .txt, .tsv or .csv file up to 1 MB.">
        <input
          {...fieldProps(id, fileError, true)}
          type="file"
          accept=".txt,.tsv,.csv,text/plain,text/csv,text/tab-separated-values"
          disabled={upload.isPending}
          onChange={(e) => setFile(e.target.files?.[0] ?? null)}
          className="block min-h-11 w-full text-sm file:mr-3 file:min-h-11 file:border file:border-border file:bg-surface file:px-4 file:text-sm file:text-foreground"
        />
      </FormField>
    </FormModal>
  );
}
