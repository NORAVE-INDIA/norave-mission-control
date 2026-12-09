"use client";

import { useRef, useState } from "react";

import { DateField } from "@/components/shared/date-field";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { MarkdownEditor } from "@/components/shared/markdown-editor";
import { Input } from "@/components/ui/input";
import { ApiError } from "@/lib/api/client";

import { type Campaign, type Piece, useSaveCampaign } from "../api/campaigns";
import { CampaignDiscountField } from "./campaign-discount";
import { CampaignPieces } from "./campaign-pieces";
import { CampaignThumb } from "./campaign-thumb";

export const NO_EDIT = "Only owners, admins and editors change campaigns.";

type Draft = { title: string; offer: string; code: string; starts_on: string; ends_on: string; thumb_asset_id: string; discount_id: string; pieces: Piece[] };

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

function draftOf(c: Campaign | null): Draft {
  return c
    ? { title: c.title, offer: c.offer, code: c.code, starts_on: c.starts_on ?? "", ends_on: c.ends_on ?? "", thumb_asset_id: c.thumb_asset_id ?? "", discount_id: c.discount?.id ?? "", pieces: c.pieces }
    : { title: "", offer: "", code: "", starts_on: "", ends_on: "", thumb_asset_id: "", discount_id: "", pieces: [] };
}

function sameDraft(a: Draft, b: Draft): boolean {
  const ids = (d: Draft) => d.pieces.map((p) => p.product_id).join(",");
  return a.title === b.title && a.offer === b.offer && a.code === b.code && a.starts_on === b.starts_on && a.ends_on === b.ends_on && a.thumb_asset_id === b.thumb_asset_id && a.discount_id === b.discount_id && ids(a) === ids(b);
}

/** The words, days, picture and pieces being typed, the version they save over, and the save itself. */
export function useCampaignDraft(campaign: Campaign | null) {
  const [draft, setDraft] = useState<Draft>(() => draftOf(campaign));
  // What the draft started from and the version it saves over; our own prompt saves move the version on.
  const [base, setBase] = useState(() => ({ draft: draftOf(campaign), version: campaign?.version ?? 0 }));
  const save = useSaveCampaign();
  // A double click sends one save: the second click lands before the button turns to Saving.
  const saving = useRef(false);
  const fields = save.error instanceof ApiError ? (save.error.fields ?? {}) : {};
  const stale = save.error instanceof ApiError && save.error.code === "STALE_VERSION";
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => {
    if (fields[k === "pieces" ? "product_ids" : k]) save.reset();
    setDraft((d) => ({ ...d, [k]: v }));
  };

  const submit = (onSaved?: (c: Campaign) => void) => {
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
          onSaved?.(c);
        },
        onSettled: () => {
          saving.current = false;
        },
      },
    );
  };

  const discard = () => {
    save.reset();
    setDraft(base.draft);
  };
  const moveVersion = (version: number) => setBase((b) => ({ ...b, version }));

  return { draft, set, version: base.version, dirty: !sameDraft(draft, base.draft), save, fields, stale, submit, discard, moveVersion };
}

export type CampaignDraft = ReturnType<typeof useCampaignDraft>;

/** Picture first, then title, offer, code, days and pieces: the same fields when a campaign is made and on its own page. */
export function CampaignFields({
  form,
  savedThumbUrl,
  savedDiscount = null,
  locked,
  editable,
}: {
  form: CampaignDraft;
  savedThumbUrl: string | null;
  savedDiscount?: Campaign["discount"];
  locked: boolean;
  editable: boolean;
}) {
  const { draft, set, fields } = form;
  return (
    <>
      <Group id="campaign-picture" label="Thumbnail" hint={editable ? "Shown wide, like a video. It is kept in the media library too." : undefined}>
        <CampaignThumb assetId={draft.thumb_asset_id} savedUrl={savedThumbUrl} title={draft.title} disabled={locked} error={fields.thumb_asset_id} onChange={(v) => set("thumb_asset_id", v)} />
      </Group>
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
      <Group id="campaign-pieces" label="Pieces">
        <CampaignPieces pieces={draft.pieces} disabled={locked} error={fields.product_ids} onChange={(v) => set("pieces", v)} />
      </Group>
      <CampaignDiscountField value={draft.discount_id} saved={savedDiscount} disabled={locked} error={fields.discount_id} onChange={(v) => set("discount_id", v)} />
    </>
  );
}
