"use client";

import { FileText, Paperclip, Pencil, Plus, Trash2, X } from "lucide-react";
import { useRef, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { DateField, dayLabel } from "@/components/shared/date-field";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";

import { type BIS, type Licence, type LicenceInput, type Vendor, licenceFileUrl, useRemoveLicence, useSaveLicence } from "../api/vendors";

const STATE_WORDS: Record<Licence["state"], string> = { not_yet: "Not yet in force", valid: "In force", ending: "Ending soon", ended: "Ended" };

/** A maker's BIS line as a small badge on a list row: only when it needs a look (ending or ended). */
export function BISBadge({ bis }: { bis: BIS | null }) {
  if (!bis || (bis.state !== "ending" && bis.state !== "ended")) return null;
  return <Badge variant={bis.state === "ended" ? "destructive" : "outline"}>{bis.state === "ended" ? "BIS ended" : "BIS ending"}</Badge>;
}

/** One line on a purchase order or a batch when the maker's BIS licence is ending or has ended (12d). */
export function BISNote({ bis, vendorName }: { bis: BIS | null; vendorName: string }) {
  if (!bis || (bis.state !== "ending" && bis.state !== "ended")) return null;
  return (
    <p className="border border-border bg-surface px-3 py-2 text-xs text-foreground">
      {bis.state === "ending"
        ? `${vendorName}'s BIS licence ends on ${dayLabel(bis.until)}. Ask the maker for the renewed one.`
        : `${vendorName}'s BIS licence has ended. Ordering footwear from them asks first until a new one is added.`}
    </p>
  );
}

type Draft = { number: string; standard: string; covers: string; valid_from: string; valid_until: string };

function draftOf(l: Licence | null): Draft {
  return l
    ? { number: l.number, standard: l.standard, covers: l.covers, valid_from: l.valid_from, valid_until: l.valid_until }
    : { number: "", standard: "", covers: "", valid_from: "", valid_until: "" };
}

type FormProps = { vendor: Vendor; licence: Licence | null; onClose: () => void };

/** Add or change a licence, with its file, in the shared form modal. */
function LicenceForm({ vendor, licence, onClose }: FormProps) {
  const save = useSaveLicence();
  const [draft, setDraft] = useState<Draft>(() => draftOf(licence));
  const [file, setFile] = useState<File | null>(null);
  const [dropFile, setDropFile] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const err = save.error instanceof ApiError ? save.error : null;
  const fields = err?.fields ?? {};
  const set = (k: keyof Draft, v: string) => {
    save.reset();
    setDraft((d) => ({ ...d, [k]: v }));
  };
  const kept = licence?.file_kind && !dropFile && !file ? licence.file_name : "";
  const submit = () => {
    // The version on the vendor now, so a retry after someone else's change goes at theirs.
    const now = licence && vendor.licences?.find((l) => l.id === licence.id);
    const body: LicenceInput = { version: now?.version ?? licence?.version ?? 0, ...draft, remove_file: dropFile && !file };
    save.mutate({ vendorId: vendor.id, licenceId: licence?.id, input: body, file }, { onSuccess: onClose });
  };
  const busy = save.isPending;
  const general = save.error && !Object.keys(fields).some((k) => k in draft) ? (fields.file ?? errorMessage(save.error)) : null;
  return (
    <FormModal
      open
      onOpenChange={(o) => !o && onClose()}
      title={licence ? `Change licence ${licence.number}` : `Add a BIS licence for ${vendor.name}`}
      description="As written on the licence. The file is kept privately and opens only here."
      submitLabel={licence ? "Save licence" : "Add licence"}
      pending={busy}
      error={general}
      onSubmit={submit}
    >
      <fieldset disabled={busy} className="grid gap-4">
        <FormField id="lic-number" label="Licence number" error={fields.number}>
          <Input {...fieldProps("lic-number", fields.number)} value={draft.number} onChange={(e) => set("number", e.target.value)} maxLength={60} autoComplete="off" className="h-11 sm:h-9" />
        </FormField>
        <FormField id="lic-standard" label="Indian Standard" hint="Like IS 17043." error={fields.standard}>
          <Input {...fieldProps("lic-standard", fields.standard)} value={draft.standard} onChange={(e) => set("standard", e.target.value)} maxLength={60} className="h-11 sm:h-9" />
        </FormField>
        <FormField id="lic-covers" label="What it covers (optional)" error={fields.covers}>
          <Input {...fieldProps("lic-covers", fields.covers)} value={draft.covers} onChange={(e) => set("covers", e.target.value)} maxLength={300} className="h-11 sm:h-9" />
        </FormField>
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField id="lic-from" label="In force from" error={fields.valid_from}>
            <DateField id="lic-from" label="In force from" value={draft.valid_from} onChange={(v) => set("valid_from", v)} invalid={Boolean(fields.valid_from)} />
          </FormField>
          <FormField id="lic-until" label="Last day in force" error={fields.valid_until}>
            <DateField id="lic-until" label="Last day in force" value={draft.valid_until} onChange={(v) => set("valid_until", v)} min={draft.valid_from || undefined} invalid={Boolean(fields.valid_until)} />
          </FormField>
        </div>
        <div className="grid gap-1">
          <p className="text-sm">The licence</p>
          <input
            ref={input}
            type="file"
            accept="application/pdf,image/jpeg,image/png,image/webp"
            className="sr-only"
            tabIndex={-1}
            aria-hidden
            onChange={(e) => {
              setFile(e.target.files?.[0] ?? null);
              e.target.value = "";
              save.reset();
            }}
          />
          {file || kept ? (
            <div className="flex items-center justify-between gap-3 border border-border px-3 py-2">
              <span className="inline-flex min-w-0 items-center gap-2 text-sm">
                <FileText aria-hidden className="size-4 shrink-0" strokeWidth={1.5} />
                <span className="truncate">{file ? file.name : kept}</span>
              </span>
              <Button
                type="button"
                variant="ghost"
                className="size-11 shrink-0 p-0 sm:size-9"
                aria-label="Take the file off"
                // Taking off a new pick goes back to the kept file; taking off the kept file removes it on save.
                onClick={() => (file ? setFile(null) : setDropFile(true))}
              >
                <X aria-hidden strokeWidth={1.5} />
              </Button>
            </div>
          ) : null}
          <Button type="button" variant="outline" className="h-11 w-fit gap-2 px-4 sm:h-9" onClick={() => input.current?.click()}>
            <Paperclip aria-hidden strokeWidth={1.5} />
            {file || kept ? "Use another file" : "Add the file"}
          </Button>
          <p className="text-xs text-muted-foreground">A photo or the PDF. Photos are kept without the phone&apos;s location.</p>
        </div>
      </fieldset>
    </FormModal>
  );
}

function LicenceRow({ vendorId, l, canChange, onEdit, onRemove }: { vendorId: string; l: Licence; canChange: boolean; onEdit: () => void; onRemove: () => void }) {
  return (
    <li className="grid gap-1 border-b border-border py-3 last:border-b-0">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <span className="font-mono text-sm text-foreground">{l.number}</span>
        <Badge variant={l.state === "ended" ? "destructive" : l.state === "valid" ? "secondary" : "outline"}>{STATE_WORDS[l.state]}</Badge>
      </div>
      <p className="text-xs text-muted-foreground">
        {[l.standard, l.covers, `${dayLabel(l.valid_from)} to ${dayLabel(l.valid_until)}`].filter(Boolean).join(", ")}
      </p>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
        {l.file_kind ? (
          <a href={licenceFileUrl(vendorId, l.id)} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center gap-1.5 text-xs underline underline-offset-4 sm:min-h-9">
            <FileText aria-hidden className="size-3.5" strokeWidth={1.5} />
            Open the licence
          </a>
        ) : (
          <span className="text-xs text-muted-foreground">No file yet</span>
        )}
        {canChange ? (
          <>
            <Button type="button" variant="ghost" className="h-11 gap-1.5 px-2 text-xs sm:h-9" onClick={onEdit}>
              <Pencil aria-hidden className="size-3.5" strokeWidth={1.5} />
              Change
            </Button>
            <Button type="button" variant="ghost" className="h-11 gap-1.5 px-2 text-xs text-danger sm:h-9" onClick={onRemove}>
              <Trash2 aria-hidden className="size-3.5" strokeWidth={1.5} />
              Remove
            </Button>
          </>
        ) : null}
      </div>
    </li>
  );
}

/**
 * BIS licences on a vendor (12d): read by everyone who sees purchase orders, added, changed and removed by owners,
 * admins and finance. Footwear must come from a BIS licensed maker; ordering it from one with none in force asks first.
 */
export function LicencesPart({ vendor }: { vendor: Vendor }) {
  const remove = useRemoveLicence();
  const [editing, setEditing] = useState<Licence | "new" | null>(null);
  const [removing, setRemoving] = useState<Licence | null>(null);
  const licences = vendor.licences ?? [];
  return (
    <section aria-labelledby="vendor-licences" className="grid gap-2 border-t border-border pt-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 id="vendor-licences" className="text-xs tracking-[0.2em] text-muted-foreground uppercase">
          BIS licences
        </h3>
        {vendor.can_change_licences ? (
          <Button type="button" variant="outline" className="h-11 gap-2 sm:h-9" onClick={() => setEditing("new")}>
            <Plus aria-hidden strokeWidth={1.5} />
            Add a licence
          </Button>
        ) : null}
      </div>
      {licences.length === 0 ? (
        <p className="text-sm text-muted-foreground">No BIS licence on record. Footwear must come from a BIS licensed maker, so ordering footwear from them asks first.</p>
      ) : (
        <ul aria-label="BIS licences">
          {licences.map((l) => (
            <LicenceRow key={l.id} vendorId={vendor.id} l={l} canChange={vendor.can_change_licences} onEdit={() => setEditing(l)} onRemove={() => setRemoving(l)} />
          ))}
        </ul>
      )}
      {!vendor.can_change_licences ? <p className="text-xs text-muted-foreground">Owners, admins and finance add and change licences.</p> : null}
      {editing ? <LicenceForm key={editing === "new" ? "new" : editing.id} vendor={vendor} licence={editing === "new" ? null : editing} onClose={() => setEditing(null)} /> : null}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(o) => {
          if (!o) {
            setRemoving(null);
            remove.reset();
          }
        }}
        title={`Remove licence ${removing?.number ?? ""}?`}
        description="It leaves the vendor and stays in the record, with who removed it."
        confirmLabel="Remove licence"
        pendingLabel="Removing"
        destructive
        pending={remove.isPending}
        error={remove.error ? errorMessage(remove.error) : null}
        onConfirm={() =>
          removing &&
          remove.mutate(
            { vendorId: vendor.id, licenceId: removing.id, version: licences.find((l) => l.id === removing.id)?.version ?? removing.version },
            { onSuccess: () => setRemoving(null) },
          )
        }
      />
    </section>
  );
}
