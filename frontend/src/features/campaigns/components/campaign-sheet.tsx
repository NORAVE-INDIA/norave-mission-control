"use client";

import { Trash2 } from "lucide-react";
import { useRef, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { DateField } from "@/components/shared/date-field";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { MarkdownEditor } from "@/components/shared/markdown-editor";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";

import { type Campaign, type Piece, STATE_LABEL, datesText, useDeleteCampaign, useSaveCampaign } from "../api/campaigns";
import { CampaignEmails } from "./campaign-emails";
import { CampaignPeople } from "./campaign-people";
import { CampaignPieces } from "./campaign-pieces";
import { CampaignPrompt } from "./campaign-prompt";
import { CampaignThumb } from "./campaign-thumb";

export const NO_EDIT = "Only owners, admins and editors change campaigns.";

type Draft = { title: string; offer: string; code: string; starts_on: string; ends_on: string; thumb_asset_id: string; pieces: Piece[] };

/** The code the server makes from a title when none is typed (mirrors CodeFrom in the campaigns package). */
export function codeFrom(title: string): string {
  const c = title.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "");
  const cut = c.length > 60 ? c.slice(0, 60).replace(/-+$/, "") : c;
  return cut || "campaign";
}

/** A labelled part that is not one input (the picture, the pieces): a group named by its label, read out with its hint. */
function Group({ id, label, hint, children }: { id: string; label: string; hint?: string; children: React.ReactNode }) {
  return (
    <div role="group" aria-labelledby={`${id}-label`} aria-describedby={hint ? `${id}-hint` : undefined} className="flex flex-col gap-1.5">
      <p id={`${id}-label`} className="text-sm leading-none font-medium">
        {label}
      </p>
      {children}
      {hint ? (
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      ) : null}
    </div>
  );
}

/** "From 8 Dec 2026" reads "from 8 Dec 2026" after a comma; month names keep their capital. */
function lowerFirst(s: string): string {
  return s.charAt(0).toLowerCase() + s.slice(1);
}

function draftOf(c: Campaign | null): Draft {
  return c
    ? { title: c.title, offer: c.offer, code: c.code, starts_on: c.starts_on ?? "", ends_on: c.ends_on ?? "", thumb_asset_id: c.thumb_asset_id ?? "", pieces: c.pieces }
    : { title: "", offer: "", code: "", starts_on: "", ends_on: "", thumb_asset_id: "", pieces: [] };
}

function sameDraft(a: Draft, b: Draft): boolean {
  const ids = (d: Draft) => d.pieces.map((p) => p.product_id).join(",");
  return a.title === b.title && a.offer === b.offer && a.code === b.code && a.starts_on === b.starts_on && a.ends_on === b.ends_on && a.thumb_asset_id === b.thumb_asset_id && ids(a) === ids(b);
}

/**
 * A campaign made or opened (15b): its title, what it offers, a code for its links, its days, a 16:9 picture, its pieces
 * and, once saved, the photo prompt. Owners, admins and editors change it; operations and viewers read.
 */
export function CampaignSheet({ campaign, editable, onOpenChange, onMade }: { campaign: Campaign | null; editable: boolean; onOpenChange: (open: boolean) => void; onMade?: (id: string) => void }) {
  const [draft, setDraft] = useState<Draft>(() => draftOf(campaign));
  // What the draft started from and the version it saves over; our own prompt saves move the version on.
  const [base, setBase] = useState(() => ({ draft: draftOf(campaign), version: campaign?.version ?? 0 }));
  const [deleting, setDeleting] = useState(false);
  const save = useSaveCampaign();
  const remove = useDeleteCampaign();
  // A double click sends one save: the second click lands before the button turns to Saving.
  const saving = useRef(false);
  const fields = save.error instanceof ApiError ? (save.error.fields ?? {}) : {};
  const stale = save.error instanceof ApiError && save.error.code === "STALE_VERSION";
  const locked = !editable || save.isPending || remove.isPending;
  const dirty = !sameDraft(draft, base.draft);
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => {
    if (fields[k === "pieces" ? "product_ids" : k]) save.reset();
    setDraft((d) => ({ ...d, [k]: v }));
  };

  const submit = () => {
    if (saving.current) return;
    saving.current = true;
    const { pieces, ...rest } = draft;
    save.mutate(
      { ...rest, product_ids: pieces.map((p) => p.product_id), version: base.version, id: campaign?.id },
      {
        onSuccess: (c) => {
          const next = draftOf(c);
          setDraft(next);
          setBase({ draft: next, version: c.version });
          // A new campaign stays open on its own address, so the prompt can be written next.
          if (!campaign) onMade?.(c.id);
        },
        onSettled: () => {
          saving.current = false;
        },
      },
    );
  };

  const confirmDelete = () => {
    if (!campaign) return;
    remove.mutate({ id: campaign.id, version: base.version }, { onSuccess: () => onOpenChange(false) });
  };
  const deleteStale = remove.error instanceof ApiError && remove.error.code === "STALE_VERSION";

  return (
    <DetailSheet
      open
      onOpenChange={(o) => !save.isPending && !remove.isPending && onOpenChange(o)}
      title={campaign ? campaign.title : "New campaign"}
      description={campaign ? `${STATE_LABEL[campaign.state]}, ${lowerFirst(datesText(campaign))}` : "A title, what it offers, its days and the pieces it is about."}
      footer={
        editable ? (
          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" className="h-11 px-4 sm:h-9" disabled={save.isPending || remove.isPending || (Boolean(campaign) && !dirty)} onClick={submit}>
              {save.isPending ? "Saving" : campaign ? "Save campaign" : "Make campaign"}
            </Button>
            {campaign ? (
              <Button type="button" variant="outline" className="h-11 gap-2 px-4 sm:h-9" disabled={locked} onClick={() => setDeleting(true)}>
                <Trash2 aria-hidden strokeWidth={1.5} />
                Delete
              </Button>
            ) : null}
          </div>
        ) : (
          <p className="text-sm text-muted-foreground">{NO_EDIT}</p>
        )
      }
    >
      <div className="grid gap-5 p-4 sm:p-5">
        <FormField id="campaign-title" label="Title" error={fields.title} hint="The team sees it here; emails and posts use it later.">
          <Input {...fieldProps("campaign-title", fields.title, true)} value={draft.title} maxLength={80} disabled={locked} onChange={(e) => set("title", e.target.value)} className="h-11 sm:h-9" />
        </FormField>
        <FormField
          id="campaign-offer"
          label="Offer"
          error={fields.offer}
          hint="One short line on what it gives shoppers, for the top of its emails."
          ai={editable ? { field: "campaign.offer", value: draft.offer, onChange: (v) => set("offer", v), disabled: locked } : undefined}
        >
          <MarkdownEditor kind="line" name="offer" value={draft.offer} onChange={(v) => set("offer", v)} field={fieldProps("campaign-offer", fields.offer, true)} disabled={locked} />
        </FormField>
        <FormField id="campaign-code" label="Code" error={fields.code} hint="Names the campaign in its links, so visits and sales from it are counted. Made from the title when left empty.">
          <Input
            {...fieldProps("campaign-code", fields.code, true)}
            value={draft.code}
            maxLength={60}
            placeholder={draft.title.trim() ? codeFrom(draft.title) : "Made from the title"}
            disabled={locked}
            onChange={(e) => set("code", e.target.value.toLowerCase())}
            className="h-11 font-mono sm:h-9"
          />
        </FormField>
        <div className="grid gap-5 sm:grid-cols-2">
          <FormField id="campaign-starts" label="First day" error={fields.starts_on}>
            <DateField id="campaign-starts" label="First day" value={draft.starts_on} onChange={(v) => set("starts_on", v)} clearable disabled={locked} invalid={Boolean(fields.starts_on)} placeholder="Not set" />
          </FormField>
          <FormField id="campaign-ends" label="Last day" error={fields.ends_on}>
            <DateField id="campaign-ends" label="Last day" value={draft.ends_on} min={draft.starts_on || undefined} onChange={(v) => set("ends_on", v)} clearable disabled={locked} invalid={Boolean(fields.ends_on)} placeholder="Not set" />
          </FormField>
        </div>
        <Group id="campaign-picture" label="Picture" hint={editable ? "Shown wide, like a video. It is kept in the media library too." : undefined}>
          <CampaignThumb assetId={draft.thumb_asset_id} savedUrl={campaign?.thumb_url ?? null} title={draft.title} disabled={locked} error={fields.thumb_asset_id} onChange={(v) => set("thumb_asset_id", v)} />
        </Group>
        <Group id="campaign-pieces" label="Pieces">
          <CampaignPieces pieces={draft.pieces} disabled={locked} error={fields.product_ids} onChange={(v) => set("pieces", v)} />
        </Group>
        {campaign ? (
          <Group id="campaign-people" label="People" hint="Who this campaign is for.">
            <CampaignPeople campaignId={campaign.id} />
          </Group>
        ) : null}
        {campaign ? (
          <Group id="campaign-emails" label="Emails" hint="Sent by the store to people who said yes to offers.">
            <CampaignEmails campaignId={campaign.id} />
          </Group>
        ) : null}
        {campaign ? (
          <FormField id="campaign-prompt" label="Photo prompt">
            <CampaignPrompt campaign={campaign} version={base.version} editable={editable} dirty={dirty} onSaved={(c) => setBase((b) => ({ ...b, version: c.version }))} />
          </FormField>
        ) : null}
        {save.error && (stale || Object.keys(fields).length === 0) ? (
          <p role="alert" className="text-sm text-danger">
            {stale ? "Someone changed this campaign since it opened. Close it and open it again to see theirs." : errorMessage(save.error)}
          </p>
        ) : null}
      </div>
      {campaign ? (
        <ConfirmDialog
          open={deleting}
          onOpenChange={(o) => {
            if (!o) remove.reset();
            setDeleting(o);
          }}
          title={`Delete ${campaign.title}?`}
          description="It leaves this list and its code is free again. Its picture and pieces stay in the media library and catalog."
          confirmLabel="Delete campaign"
          pendingLabel="Deleting"
          pending={remove.isPending}
          destructive
          error={remove.error ? (deleteStale ? "Someone changed this campaign since it opened. Close it and open it again first." : errorMessage(remove.error)) : null}
          onConfirm={confirmDelete}
        />
      ) : null}
    </DetailSheet>
  );
}
