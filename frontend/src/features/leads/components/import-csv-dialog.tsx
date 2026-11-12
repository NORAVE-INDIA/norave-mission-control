"use client";

import { useId, useState } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { PxSelect } from "@/components/shared/px-select";
import { errorMessage } from "@/lib/api/client";

import { useImportLeads } from "../api/hooks";
import { LEAD_KINDS } from "../api/schemas";

const MAX_BYTES = 5_000_000;

/** Bring in a CSV, for example the results file of a Google Maps scraper run, as leads. */
export function ImportCsvDialog({ open, onOpenChange, onDone }: { open: boolean; onOpenChange: (o: boolean) => void; onDone: (text: string) => void }) {
  const fileId = useId();
  const kindId = useId();
  const [file, setFile] = useState<File | null>(null);
  const [kind, setKind] = useState<string>("supplier");
  const upload = useImportLeads();
  const fileError = file && file.size > MAX_BYTES ? "The file is larger than 5 MB. Split it and import the parts." : undefined;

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
      title="Import leads from a CSV"
      description="A row needs a name (or title) column. Phone, website, address, city, category, link, rating and review count are read when present. Places already in leads are skipped."
      submitLabel="Import"
      savingLabel="Importing"
      pending={upload.isPending}
      submitDisabled={!file || Boolean(fileError)}
      error={upload.error ? errorMessage(upload.error) : null}
      onSubmit={() =>
        file &&
        upload.mutate(
          { file, kind },
          {
            onSuccess: (r) => {
              setFile(null);
              onOpenChange(false);
              onDone(r.skipped ? `${r.saved} imported, ${r.skipped} already in leads or without a name.` : `${r.saved} imported.`);
            },
          },
        )
      }
    >
      <FormField id={fileId} label="CSV file" error={fileError} hint="A .csv or .tsv file up to 5 MB, at most 2,000 rows.">
        <input
          {...fieldProps(fileId, fileError, true)}
          type="file"
          accept=".csv,.tsv,.txt,text/csv,text/plain,text/tab-separated-values"
          disabled={upload.isPending}
          onChange={(e) => setFile(e.target.files?.[0] ?? null)}
          className="block min-h-11 w-full text-sm file:mr-3 file:min-h-11 file:border file:border-border file:bg-surface file:px-4 file:text-sm file:text-foreground"
        />
      </FormField>
      <FormField id={kindId} label="Save as">
        <PxSelect id={kindId} value={kind} items={LEAD_KINDS} onChange={setKind} disabled={upload.isPending} />
      </FormField>
    </FormModal>
  );
}
