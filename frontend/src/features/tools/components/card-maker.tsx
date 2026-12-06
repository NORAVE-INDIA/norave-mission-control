"use client";

import { Eye, FileText, IdCard, ImageDown } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { Panel } from "@/components/shared/panel";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { ApiError, errorMessage, saveDownload } from "@/lib/api/client";

import { type CardFormat, type CardLines, makeCard, useCardStart } from "../api/card";

const FIELDS: { key: keyof CardLines; label: string; max: number; hint?: string; type?: "email" | "tel" }[] = [
  { key: "name", label: "Name", max: 32 },
  { key: "title", label: "Title", max: 28 },
  { key: "phone", label: "Phone", max: 20, type: "tel" },
  { key: "email", label: "Email", max: 40, type: "email" },
  { key: "shop", label: "Shop", max: 28, hint: "The store's address, at the foot of the back." },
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
 * Nothing is kept: the form starts again from the person's name and the brand's contact each visit.
 */
export function CardMaker() {
  const start = useCardStart();
  return (
    <Panel title="Visiting card" icon={IdCard} description="Your card with the brand on the front, ready for the print shop or a chat.">
      {start.isPending ? (
        <CardMakerSkeleton />
      ) : start.error ? (
        <p role="alert" className="text-sm text-danger">
          {errorMessage(start.error)}
        </p>
      ) : (
        <CardForm initial={start.data.card} />
      )}
    </Panel>
  );
}

function CardForm({ initial }: { initial: CardLines }) {
  const [lines, setLines] = useState(initial);
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState<CardFormat | "show" | null>(null);
  const [shown, setShown] = useState<{ front: string; back: string } | null>(null);
  // The pictures in memory, let go when new ones replace them or the page closes.
  const urls = useRef<string[]>([]);
  useEffect(() => () => urls.current.splice(0).forEach((u) => URL.revokeObjectURL(u)), []);

  const fields = error instanceof ApiError ? (error.fields ?? {}) : {};
  const set = (key: keyof CardLines, v: string) => {
    setLines((l) => ({ ...l, [key]: v }));
    if (error) setError(null);
    setShown(null);
  };

  const run = async (what: CardFormat | "show") => {
    if (busy) return;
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
      <div className="grid gap-4 sm:grid-cols-2">
        {FIELDS.map((f) => (
          <FormField key={f.key} id={`card-${f.key}`} label={f.label} error={fields[f.key]} hint={f.hint}>
            <Input
              {...fieldProps(`card-${f.key}`, fields[f.key], Boolean(f.hint))}
              type={f.type ?? "text"}
              value={lines[f.key]}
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
