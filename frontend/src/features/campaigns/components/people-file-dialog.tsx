"use client";

import { useId, useState } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { ApiError, errorMessage } from "@/lib/api/client";

import { type FilePreview, MAX_FILE_BYTES, addedText, peopleText, useImportFile, usePreviewFile } from "../api/people";

const TOO_BIG = "The file is too big. Split it and import the parts.";

/** The preview of a file in lines: what it holds and what importing it adds. */
function PreviewLines({ p }: { p: FilePreview }) {
  const n = (v: number) => v.toLocaleString("en-IN");
  const lines = [
    `${peopleText(p.found)} found in ${n(p.rows)} ${p.rows === 1 ? "row" : "rows"}: ${n(p.with_email)} with an email, ${n(p.phone_only)} with a number only.`,
    p.joined ? `${n(p.joined)} ${p.joined === 1 ? "line was" : "lines were"} the same person as another and joined into one.` : "",
    p.norave_people ? `${n(p.norave_people)} already shop with NORAVÉ and are kept as a link to them.` : "",
    p.already ? `${n(p.already)} ${p.already === 1 ? "is" : "are"} on this campaign already.` : "",
  ].filter(Boolean);
  return (
    <div className="flex flex-col gap-2 border border-border p-3 text-sm" aria-live="polite">
      <p className="font-medium">{p.new ? `${peopleText(p.new)} new to this campaign.` : "Nobody new to add."}</p>
      {lines.map((l) => (
        <p key={l} className="text-muted-foreground">
          {l}
        </p>
      ))}
      {p.unread_total ? (
        <div className="flex flex-col gap-1">
          <p>
            {n(p.unread_total)} {p.unread_total === 1 ? "line has" : "lines have"} no email or number we could read
            {p.unread_total > p.unread.length ? `. The first ${n(p.unread.length)} are below.` : ":"}
          </p>
          <ul className="max-h-40 overflow-y-auto border border-border bg-surface px-2 py-1 text-xs">
            {p.unread.map((u) => (
              <li key={u.line} className="truncate py-0.5">
                <span className="text-muted-foreground tabular-nums">Line {u.line}: </span>
                {u.text}
              </li>
            ))}
          </ul>
        </div>
      ) : null}
    </div>
  );
}

/**
 * Add people from a file (15c): a sheet saved as CSV, contacts saved from a phone, or plain lines. The file is read
 * first and nothing is saved until Import is pressed; the server reads it again then.
 */
export function PeopleFileDialog({ campaignId, open, onOpenChange, onDone }: { campaignId: string; open: boolean; onOpenChange: (o: boolean) => void; onDone: (text: string) => void }) {
  const fileId = useId();
  const [file, setFile] = useState<File | null>(null);
  const preview = usePreviewFile(campaignId);
  const save = useImportFile(campaignId);
  const pending = preview.isPending || save.isPending;
  const failed = save.error ?? preview.error;
  const fileError = file && file.size > MAX_FILE_BYTES ? TOO_BIG : failed instanceof ApiError ? failed.fields?.file : undefined;
  const read = preview.data;

  const close = (o: boolean) => {
    if (pending) return;
    if (!o) {
      setFile(null);
      preview.reset();
      save.reset();
    }
    onOpenChange(o);
  };

  const submit = () => {
    if (!file) return;
    if (!read) {
      preview.mutate(file);
      return;
    }
    save.mutate(file, {
      onSuccess: (r) => {
        onDone(addedText(r));
        close(false);
      },
    });
  };

  return (
    <FormModal
      open={open}
      onOpenChange={close}
      title="Add from a file"
      description="Anyone already on this campaign stays on it once. Nothing is added until you import."
      submitLabel={read ? `Import ${peopleText(read.new)}` : "Read the file"}
      savingLabel={read ? "Importing" : "Reading"}
      pending={pending}
      submitDisabled={!file || Boolean(fileError) || (read !== undefined && read.new === 0)}
      error={failed && !fileError ? errorMessage(failed) : null}
      onSubmit={submit}
    >
      <FormField
        id={fileId}
        label="File"
        error={fileError}
        hint="A sheet saved as CSV, contacts saved from a phone, or plain lines with an email or a number. An Excel sheet: save it as CSV first."
      >
        <input
          {...fieldProps(fileId, fileError, true)}
          type="file"
          accept=".csv,.tsv,.txt,.md,.vcf,.json,text/*,application/json"
          disabled={pending}
          onChange={(e) => {
            setFile(e.target.files?.[0] ?? null);
            preview.reset();
            save.reset();
          }}
          className="block min-h-11 w-full text-sm file:mr-3 file:min-h-11 file:border file:border-border file:bg-surface file:px-4 file:text-sm file:text-foreground"
        />
      </FormField>
      {read ? <PreviewLines p={read} /> : null}
    </FormModal>
  );
}
