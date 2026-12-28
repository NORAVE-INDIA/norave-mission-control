"use client";

import { ArrowLeft, ChevronRight, Gem, House, Mail, Megaphone, Menu, Palette, Search, Signpost, Sparkles, Store, Venus, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { memo } from "react";

import { NewsPart, RowDot } from "@/features/news/components/news-bits";
import type { ReadinessItem } from "@/features/publish/api/schemas";
import { cn } from "@/lib/utils";

import { partSummary, readinessPart, SITE_PARTS, type HubValues, type SitePartId } from "../lib/site-parts";

const ICON: Record<SitePartId, LucideIcon> = { mode: Store, brand: Gem, words: Megaphone, menu: Menu, home: House, look: Palette, season: Sparkles, women: Venus, emails: Mail, seo: Search, redirects: Signpost };

type CardProps = { part: (typeof SITE_PARTS)[number]; summary: string; changed: boolean; replace: boolean };

const HubCard = memo(function HubCard({ part, summary, changed, replace }: CardProps) {
  const Icon = ICON[part.id];
  return (
    <li>
      <Link
        href={`/site?part=${part.id}`}
        replace={replace}
        scroll={false}
        // Focus comes back here from a part; the margins keep the card clear of the top bar and the Save bar.
        className="group flex h-full min-h-24 scroll-mt-20 scroll-mb-44 items-start gap-3 border sm:scroll-mb-24 border-border bg-background p-4 outline-none transition-[border-color,transform] duration-150 ease-out hover:border-border-strong focus-visible:ring-2 focus-visible:ring-ring active:scale-[0.99] sm:p-5"
      >
        <Icon aria-hidden strokeWidth={1.5} className="mt-0.5 size-5 shrink-0 text-muted-foreground" />
        <span className="grid min-w-0 flex-1 gap-1">
          <span className="flex flex-wrap items-center gap-2 font-display text-lg leading-snug text-foreground">
            {part.title}
            {/* The store design switch's news lives in Store mode, so its dot shows on the card too. */}
            {part.id === "mode" ? <RowDot tab="/site" row="design" /> : null}
            {part.id === "season" ? <RowDot tab="/site" row="season" /> : null}
            {part.id === "women" ? <RowDot tab="/site" row="women" /> : null}
            {changed ? <span className="border border-border-strong px-1.5 py-px font-sans text-[0.65rem] uppercase tracking-label text-foreground">Not saved</span> : null}
          </span>
          <span className="truncate text-sm text-foreground">{summary}</span>
          <span className="text-xs text-muted-foreground">{part.text}</span>
        </span>
        <ChevronRight aria-hidden strokeWidth={1.5} className="mt-1 size-4 shrink-0 text-muted-foreground transition-transform duration-150 ease-out group-hover:translate-x-0.5" />
      </Link>
    </li>
  );
});

/**
 * The Site hub (E5): one card per part with what it holds now and whether it has unsaved changes. A card opens its
 * part; everything stays one draft with one Save and Publish in the bar below. `replace` keeps unsaved moves out of
 * the history, so Back still meets the leave question. The editor fades the hub and the parts in and out.
 */
export function SiteHub({ values, changed, replace }: { values: HubValues; changed: ReadonlySet<SitePartId>; replace: boolean }) {
  return (
    <ul aria-label="Parts of the site" className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
      {SITE_PARTS.map((p) => (
        <HubCard key={p.id} part={p} summary={partSummary(p.id, values)} changed={changed.has(p.id)} replace={replace} />
      ))}
    </ul>
  );
}

/** The way back from a part to the hub, with where the person is. */
export function PartTrail({ part, replace }: { part: SitePartId; replace: boolean }) {
  const title = SITE_PARTS.find((p) => p.id === part)?.title;
  return (
    <nav aria-label="Where you are" className="mb-4 flex flex-wrap items-center gap-x-2 text-sm">
      <Link href="/site" replace={replace} scroll={false} className="inline-flex min-h-11 items-center gap-1.5 text-muted-foreground underline-offset-4 outline-none hover:text-foreground hover:underline focus-visible:underline sm:min-h-9">
        <ArrowLeft aria-hidden strokeWidth={1.5} className="size-4" />
        Site
      </Link>
      <span aria-hidden className="text-muted-foreground">/</span>
      {/* Focus lands here when the part opens, so a screen reader says where the person now is. */}
      <span aria-current="page" data-part-title="" tabIndex={-1} className="scroll-mt-24 text-foreground outline-none">
        {title}
      </span>
    </nav>
  );
}

/**
 * What to look at before publishing. On the hub every item shows; in a part only its own. An item fixed in Pages
 * (a section of a page) leads to Pages.
 */
export function ReadinessList({ items, part, onJump }: { items: readonly ReadinessItem[]; part: SitePartId | null; onJump: (item: ReadinessItem) => void }) {
  const mine = part ? items.filter((i) => readinessPart(i.section) === part) : items;
  if (mine.length === 0) return null;
  const row = (i: ReadinessItem) => cn("flex min-h-11 items-center underline-offset-4 hover:underline sm:min-h-8", i.level === "required" ? "font-medium text-foreground" : "text-muted-foreground");
  return (
    // A link on the live site that leads nowhere (news site_link_broken) is listed here, so its dot lands here.
    <NewsPart row="links" part="links" className="mt-4 border border-border px-4 py-3">
      <p aria-hidden className="text-[0.65rem] uppercase tracking-label text-muted-foreground">Before publishing</p>
      <ul aria-label="Before publishing" className="mt-1 text-sm">
        {mine.map((i) => (
          <li key={`${i.code}-${i.message}`}>
            {readinessPart(i.section) === null ? (
              <Link href="/pages" className={row(i)}>
                {i.message}
              </Link>
            ) : (
              <a href={`#${i.section}`} onClick={(e) => { e.preventDefault(); onJump(i); }} className={row(i)}>
                {i.message}
              </a>
            )}
          </li>
        ))}
      </ul>
    </NewsPart>
  );
}
