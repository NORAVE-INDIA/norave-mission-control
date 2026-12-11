"use client";

import { useQueryClient } from "@tanstack/react-query";
import { Eye, FileText, History, IdCard, ImageDown, RotateCcw, Save } from "lucide-react";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { Panel } from "@/components/shared/panel";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { ApiError, errorMessage, saveDownload } from "@/lib/api/client";

import { type CardFormat, type CardLines, type CardState, cardKey, cardTemplateSchema, makeCard, readCard, saveCardDefaults, useCardStart } from "../api/card";

const FIELDS: { key: keyof CardLines; label: string; max: number; hint?: string; type?: "email" | "tel" }[] = [
  { key: "name", label: "Name", max: 32, hint: "Your account name by default. Changes here are for this print only." },
  { key: "title", label: "Title", max: 28 },
  { key: "phone", label: "Phone", max: 20, type: "tel" },
  { key: "email", label: "Email", max: 40, type: "email" },
  { key: "shop", label: "Shop", max: 28, hint: "The production shop address by default, without https://. You can change it." },
  { key: "instagram", label: "Instagram", max: 28 },
  { key: "tagline", label: "Tagline", max: 28, hint: "Under the small brand mark on the back." },
  { key: "subtext", label: "Line under the brand", max: 24, hint: "On the front, under the brand." },
];

const SIDES = [
  { side: "front", label: "Front" },
  { side: "back", label: "Back" },
] as const;

export function CardMakerSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="grid gap-4 sm:grid-cols-2">
      {FIELDS.map((f, i) => (
        <div key={f.key} className="grid gap-2">
          <Skeleton className={`h-3.5 ${skeletonWidth(i)}`} />
          <Skeleton className="h-11 w-full sm:h-9" />
        </div>
      ))}
    </div>
  );
}

/**
 * The visiting card (Phase 17d2), moved from the workspace portal: the person's lines under the brand from Brand and
 * site, shown as both sides, then saved as the print PDF (front and back at the card's size) or a picture of a side.
 * Shared fields are saved for the team. The name starts fresh from the signed-in account on every read.
 */
export function CardMaker() {
  const start = useCardStart();
  const { can } = useSession();
  return (
    <Panel title="Visiting card" icon={IdCard} description="Your card with the brand on the front, ready for the print shop or a chat.">
      {start.isPending ? (
        <CardMakerSkeleton />
      ) : start.error && !start.data ? (
        <div className="grid gap-3">
          <p role="alert" className="text-sm text-danger">{errorMessage(start.error)}</p>
          <Button variant="outline" className="min-h-11 justify-self-start" disabled={start.isFetching} onClick={() => void start.refetch()}>{start.isFetching ? "Trying" : "Try again"}</Button>
        </div>
      ) : (
        start.data ? <CardForm initial={start.data} canSave={can("content.edit")} canAudit={can("audit.view")} /> : null
      )}
    </Panel>
  );
}

function CardForm({ initial, canSave, canAudit }: { initial: CardState; canSave: boolean; canAudit: boolean }) {
  const client = useQueryClient();
  const [saved, setSaved] = useState(initial);
  const [lines, setLines] = useState(initial.card);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState<CardFormat | "show" | "defaults" | "reload" | null>(null);
  const working = useRef(false);
  const [shown, setShown] = useState<{ front: string; back: string } | null>(null);
  // The pictures in memory, let go when new ones replace them or the page closes.
  const urls = useRef<string[]>([]);
  useEffect(() => () => urls.current.splice(0).forEach((u) => URL.revokeObjectURL(u)), []);

  const clearPreview = () => {
    urls.current.splice(0).forEach((u) => URL.revokeObjectURL(u));
    setShown(null);
  };
  const changed = JSON.stringify(cardTemplateSchema.parse(lines)) !== JSON.stringify(cardTemplateSchema.parse(saved.card));

  const fields = error instanceof ApiError ? (error.fields ?? {}) : {};
  const set = (key: keyof CardLines, v: string) => {
    setLines((l) => ({ ...l, [key]: v }));
    if (error) setError(null);
    setNotice("");
    clearPreview();
  };

  const reset = () => {
    if (working.current) return;
    setLines(saved.defaults);
    setError(null);
    clearPreview();
    setNotice(canSave ? "Original defaults restored in this form. Save defaults to apply them to the team." : "Original defaults restored in this form.");
  };

  const saveDefaults = async (reload = false) => {
    if (working.current || (!reload && !canSave)) return;
    working.current = true;
    setBusy(reload ? "reload" : "defaults");
    setError(null);
    setNotice("");
    try {
      const next = reload ? await readCard() : await saveCardDefaults(lines, saved.version);
      // Keep a temporary print name when saving the team fields; a reload starts from the account again.
      setLines(reload ? next.card : { ...next.card, name: lines.name });
      setSaved(next);
      client.setQueryData(cardKey, next);
      clearPreview();
      setNotice(reload ? "Saved defaults loaded." : "Defaults saved for the team. Each person's name comes from their account.");
    } catch (e) { setError(e); }
    finally { working.current = false; setBusy(null); }
  };

  const run = async (what: CardFormat | "show") => {
    if (working.current) return;
    working.current = true;
    setBusy(what);
    setError(null);
    try {
      if (what === "show") {
        const [front, back] = await Promise.all([makeCard(lines, "front"), makeCard(lines, "back")]);
        urls.current.splice(0).forEach((u) => URL.revokeObjectURL(u));
        const next = { front: URL.createObjectURL(front.blob), back: URL.createObjectURL(back.blob) };
        urls.current.push(next.front, next.back);
        setShown(next);
      } else {
        saveDownload(await makeCard(lines, what));
      }
    } catch (e) {
      setError(e);
    } finally {
      working.current = false;
      setBusy(null);
    }
  };

  return (
    <form
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        void run("show");
      }}
      className="grid gap-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border pb-4">
        <div className="grid gap-1 text-sm">
          <p className="text-foreground">{changed ? "Unsaved team defaults" : "Shared team defaults"}</p>
          <p className="text-xs text-muted-foreground">{canSave ? "Save changes for everyone. Your name is not shared." : "Only owners, admins and editors save shared defaults. You can still change your card and download it."}</p>
        </div>
        {canAudit ? <Link href="/audit?action=visiting_card.defaults_saved" className="inline-flex min-h-11 items-center gap-2 text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"><History aria-hidden className="size-4" />Change history</Link> : null}
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        {FIELDS.map((f) => (
          <FormField key={f.key} id={`card-${f.key}`} label={f.label} error={fields[f.key]} hint={f.hint}>
            <Input
              {...fieldProps(`card-${f.key}`, fields[f.key], Boolean(f.hint))}
              type={f.type ?? "text"}
              value={lines[f.key]}
              placeholder={saved.defaults[f.key] || `Add ${f.label.toLowerCase()}`}
              maxLength={f.max}
              autoComplete="off"
              disabled={busy !== null}
              onChange={(e) => set(f.key, e.target.value)}
              className="h-11 sm:h-9"
            />
          </FormField>
        ))}
      </div>
      {error && Object.keys(fields).length === 0 ? (
        <p role="alert" className="text-sm text-danger">
          {errorMessage(error)}
        </p>
      ) : null}
      {error instanceof ApiError && error.code === "CARD_DEFAULTS_CHANGED" ? <Button type="button" variant="outline" className="min-h-11 justify-self-start" disabled={busy !== null} onClick={() => void saveDefaults(true)}>{busy === "reload" ? "Loading" : "Load saved defaults"}</Button> : null}
      {notice ? <p role="status" className="text-sm text-foreground">{notice}</p> : null}
      <div className="flex flex-wrap gap-2 border-b border-border pb-5">
        {canSave ? <Button type="button" className="min-h-11 gap-2 px-4" disabled={busy !== null} onClick={() => void saveDefaults()}><Save aria-hidden strokeWidth={1.5} />{busy === "defaults" ? "Saving defaults" : "Save defaults"}</Button> : null}
        <Button type="button" variant="outline" className="min-h-11 gap-2 px-4" disabled={busy !== null} onClick={reset}><RotateCcw aria-hidden strokeWidth={1.5} />Reset to defaults</Button>
      </div>
      <div className="flex flex-wrap gap-2">
        <Button type="submit" className="h-11 gap-2 px-4 sm:h-9" disabled={busy !== null}>
          <Eye aria-hidden strokeWidth={1.5} />
          {busy === "show" ? "Making" : "Show the card"}
        </Button>
        <Button type="button" variant="outline" className="h-11 gap-2 px-4 sm:h-9" disabled={busy !== null} onClick={() => void run("pdf")}>
          <FileText aria-hidden strokeWidth={1.5} />
          {busy === "pdf" ? "Saving" : "Print PDF"}
        </Button>
        {SIDES.map((s) => (
          <Button key={s.side} type="button" variant="outline" className="h-11 gap-2 px-4 sm:h-9" disabled={busy !== null} onClick={() => void run(s.side)}>
            <ImageDown aria-hidden strokeWidth={1.5} />
            {busy === s.side ? "Saving" : `${s.label} picture`}
          </Button>
        ))}
      </div>
      {busy === "show" ? (
        <div className="grid gap-4 sm:grid-cols-2">
          <Skeleton aria-label="Making the card" className="aspect-[89/51] w-full rounded-none" />
          <Skeleton className="aspect-[89/51] w-full rounded-none" />
        </div>
      ) : shown ? (
        <div className="grid gap-4 sm:grid-cols-2">
          {SIDES.map((s) => (
            <figure key={s.side} className="grid gap-2">
              {/* A made picture in memory at the card's own size: next/image has nothing to resize. */}
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={shown[s.side]} alt={`The card's ${s.side}`} width={890} height={510} className="aspect-[89/51] w-full border border-border bg-white" />
              <figcaption className="text-xs tracking-label text-muted-foreground uppercase">{s.label}</figcaption>
            </figure>
          ))}
        </div>
      ) : null}
    </form>
  );
}
