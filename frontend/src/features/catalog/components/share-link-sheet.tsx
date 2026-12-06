"use client";

import { Aperture, Layers, Power } from "lucide-react";
import { useRef, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { CopyButton } from "@/components/shared/copy-button";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { PxSelect } from "@/components/shared/px-select";
import { WhenField } from "@/components/shared/when-field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useCollections } from "../api/collection-hooks";
import { type ShareInput, type ShareLink, shareUrl, useSaveShareLink, useSetShareLinkActive } from "../api/share-links";
import { ShareOpenings } from "./share-openings";

const KINDS = [
  { value: "lookbook", label: "The lookbook", icon: Aperture },
  { value: "collection", label: "A collection", icon: Layers },
] as const;

type Draft = Omit<ShareInput, "version">;

/** What a link is now, in words: live, switched off, or ended. */
export function shareState(l: ShareLink): string {
  if (!l.active) return "Switched off";
  if (!l.live) return "Ended";
  return "Live";
}

/**
 * A share link made or opened (Phase 17a): its name, what it shares (chosen once, when it is made), the email gate and
 * an end. Once made, its address is shown to copy. Owners, admins and editors change it; everyone else reads.
 */
export function ShareLinkSheet({
  link,
  start,
  editable,
  onOpenChange,
}: {
  link: ShareLink | null;
  start?: Partial<Draft>;
  editable: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const [draft, setDraft] = useState<Draft>(() =>
    link
      ? { name: link.name, kind: link.kind, collection_id: link.collection_id ?? "", gate: link.gate, ends_at: link.ends_at }
      : { name: "", kind: "lookbook", collection_id: "", gate: true, ends_at: null, ...start },
  );
  const save = useSaveShareLink();
  const toggle = useSetShareLinkActive();
  const collections = useCollections("live", "", !link && draft.kind === "collection");
  // A double click sends one save: the second click lands before the button turns to Saving.
  const saving = useRef(false);
  const fields = save.error instanceof ApiError ? (save.error.fields ?? {}) : {};
  const stale = save.error instanceof ApiError && save.error.code === "STALE_VERSION";
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => {
    if (fields[k]) save.reset();
    setDraft((d) => ({ ...d, [k]: v }));
  };
  const locked = !editable || save.isPending;

  const submit = () => {
    if (saving.current) return;
    saving.current = true;
    save.mutate(
      { ...draft, version: link?.version ?? 0, id: link?.id },
      {
        // A new link stays open to copy its address; a saved one closes.
        onSuccess: () => {
          saving.current = false;
          if (link) onOpenChange(false);
        },
        onError: () => {
          saving.current = false;
        },
      },
    );
  };
  const made = link ?? (save.data && !link ? save.data : null);

  return (
    <DetailSheet
      open
      onOpenChange={(o) => !save.isPending && onOpenChange(o)}
      title={made ? made.name : "New share link"}
      description={made ? `${shareState(made)}, ${made.kind === "lookbook" ? "the lookbook" : made.collection_name}` : "A private address for the lookbook or a collection."}
      footer={
        editable ? (
          <div className="flex flex-wrap items-center gap-2">
            {!made || link ? (
              <Button type="button" className="h-11 px-4 sm:h-9" disabled={save.isPending} onClick={submit}>
                {save.isPending ? "Saving" : link ? "Save link" : "Make link"}
              </Button>
            ) : null}
            {made ? (
              <Button
                type="button"
                variant="outline"
                className="h-11 gap-2 px-4 sm:h-9"
                disabled={toggle.isPending}
                onClick={() => toggle.mutate({ id: made.id, active: !made.active })}
              >
                <Power aria-hidden strokeWidth={1.5} />
                {toggle.isPending ? "Saving" : made.active ? "Switch off" : "Switch on"}
              </Button>
            ) : null}
          </div>
        ) : (
          <p className="text-sm text-muted-foreground">Only owners, admins and editors share links.</p>
        )
      }
    >
      <div className="grid gap-5 p-4 sm:p-5">
        {made ? (
          <div className="grid gap-2 border border-border p-3">
            <p className="text-xs tracking-label text-muted-foreground uppercase">The address</p>
            <p className="font-mono text-sm break-all text-foreground">{shareUrl(made.key)}</p>
            <div className="flex flex-wrap items-center gap-3">
              <CopyButton value={shareUrl(made.key)} label="Copy link" />
              <span className="text-xs text-muted-foreground">
                {made.gate ? "Asks for an email and sends a code before anything shows." : "Anyone with the address sees it."}
              </span>
            </div>
            {toggle.error ? <p role="alert" className="text-xs text-danger">{errorMessage(toggle.error)}</p> : null}
          </div>
        ) : null}
        {!made || link ? (
          <>
            <FormField id="share-name" label="Name" error={fields.name} hint="Who it is for, for the team. Visitors never see it.">
              <Input
                {...fieldProps("share-name", fields.name, true)}
                value={draft.name}
                maxLength={80}
                disabled={locked}
                onChange={(e) => set("name", e.target.value)}
                className="h-11 sm:h-9"
              />
            </FormField>
            {link ? (
              <p className="text-sm text-foreground">Shares {link.kind === "lookbook" ? "the lookbook" : link.collection_name}. To share something else, make a new link.</p>
            ) : (
              <>
                <ChoiceToggle label="Share" options={KINDS} value={draft.kind} disabled={locked} onChange={(v) => set("kind", v)} />
                {draft.kind === "collection" ? (
                  <FormField id="share-collection" label="Collection" error={fields.collection_id}>
                    <PxSelect
                      id="share-collection"
                      value={draft.collection_id}
                      onChange={(v) => set("collection_id", v)}
                      items={(collections.data?.items ?? []).filter((c) => c.status === "active").map((c) => ({ value: c.id, label: c.name }))}
                      placeholder={collections.isPending ? "Loading collections" : collections.data?.items.some((c) => c.status === "active") ? "Choose a collection" : "No collection is live on the store yet"}
                      disabled={locked}
                      invalid={Boolean(fields.collection_id)}
                      className="h-11 sm:h-9"
                    />
                  </FormField>
                ) : null}
              </>
            )}
            <label className="flex min-h-11 items-start justify-between gap-3 text-sm">
              <span className="grid gap-0.5">
                Ask for an email first
                <span className="text-xs text-muted-foreground">A code goes to the email; the looks show once it is typed, with the email faint in a corner.</span>
              </span>
              <Switch checked={draft.gate} disabled={locked} onCheckedChange={(v) => set("gate", v)} />
            </label>
            <WhenField label="Ends" value={draft.ends_at} onChange={(v) => set("ends_at", v)} error={fields.ends_at} disabled={locked} />
            {save.error && (stale || Object.keys(fields).length === 0) ? (
              <p role="alert" className="text-sm text-danger">
                {stale ? "Someone changed this link since it opened. Close it and open it again to see theirs." : errorMessage(save.error)}
              </p>
            ) : null}
          </>
        ) : null}
        {made ? <ShareOpenings linkId={made.id} allowed={editable} /> : null}
      </div>
    </DetailSheet>
  );
}
