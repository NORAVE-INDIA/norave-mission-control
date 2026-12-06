"use client";

import { useEffect, useRef, useState } from "react";

import { BlinkingDot } from "@/components/shared/blinking-dot/blinking-dot";
import { Button } from "@/components/ui/button";

import { useMarkSeen, useNews, useSeenAll } from "../api/hooks";
import type { NewsItem } from "../api/schemas";
import { dotLabel, partItems, rowMark, tabMarks } from "../lib/news";

/** How long a part must be on screen before it counts as seen, so scrolling past is not reading. */
export const SEEN_AFTER_MS = 1200;

/** The dot on a row of a tab's list (an order, a ticket), when that row holds news for this person. */
export function RowDot({ tab, row }: { tab: string; row: string }) {
  const { data } = useNews();
  const m = rowMark(data, tab, row);
  if (m.count === 0) return null;
  return <BlinkingDot at="row" loud={m.loud} blinking={m.blinking} label={dotLabel(m)} />;
}

/**
 * A part of a row's sheet that news can lead to (the request to cancel, a ticket's messages; part "" is the sheet
 * itself). It shows the dot, scrolls into view and takes the focus when it holds news, and marks the news seen for
 * this person once it has been on screen for SEEN_AFTER_MS; the dot then stops blinking but stays until the sheet
 * closes. `dot` false keeps the dot off (the sheet itself).
 */
export function NewsPart({ row, part, dot = true, className, children }: { row: string; part: string; dot?: boolean; className?: string; children: React.ReactNode }) {
  const { data } = useNews();
  const seen = useMarkSeen();
  const ref = useRef<HTMLDivElement>(null);
  const items = partItems(data, row, part);
  const keys = items.map((i) => `${i.kind}:${i.key}`).join(",");

  // Marking seen drops the item from the feed, but the dot stays until the sheet closes (this part unmounts): keep
  // what this row has shown, blinking while unseen and steady once seen.
  const [held, setHeld] = useState<{ row: string; items: NewsItem[] }>({ row, items: [] });
  const base = held.row === row ? held.items : [];
  const fresh = items.filter((i) => !base.some((h) => h.kind === i.kind && h.key === i.key));
  if (held.row !== row || fresh.length > 0) setHeld({ row, items: [...base, ...fresh] });
  const shown = [...base, ...fresh];
  const has = shown.length > 0;

  // Lead the eye and the keyboard here once, when the sheet opens on news; never later, so a shopper writing again
  // while a reply is being typed does not pull the cursor away.
  const led = useRef(false);
  useEffect(() => {
    if (!has || !dot || !ref.current || led.current) return;
    const el = ref.current;
    // After the sheet has placed its own first focus, so this one is the one that stays.
    const later = setTimeout(() => {
      if (el.offsetParent === null) return; // hidden (a closed row's details): lead when it is shown
      led.current = true;
      // A part taller than the screen shows its top, where its dot is, not its bottom.
      el.scrollIntoView({ block: el.offsetHeight > window.innerHeight * 0.8 ? "start" : "nearest", behavior: "smooth" });
      if (!document.activeElement?.matches("input, textarea, [contenteditable='true']")) el.focus({ preventScroll: true });
    }, 120);
    return () => clearTimeout(later);
  }, [has, dot]);

  useEffect(() => {
    const el = ref.current;
    if (!keys || !el) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const send = () => {
      const byKind = new Map<string, string[]>();
      for (const pair of keys.split(",")) {
        const [kind, key] = pair.split(":");
        byKind.set(kind, [...(byKind.get(kind) ?? []), key]);
      }
      for (const [kind, list] of byKind) seen.mutate({ kind, keys: list });
    };
    const watch = new IntersectionObserver(([e]) => {
      if (e?.isIntersecting) timer = setTimeout(send, SEEN_AFTER_MS);
      else if (timer) clearTimeout(timer);
      // Any part of it on screen counts: a long conversation on a phone is never 40 percent visible at once.
    }, { threshold: 0 });
    watch.observe(el);
    return () => {
      watch.disconnect();
      if (timer) clearTimeout(timer);
    };
    // seen.mutate is stable; the keys string is what changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [keys]);

  const loud = shown.some((i) => i.loud);
  const blinking = items.length > 0;
  return (
    <div ref={ref} tabIndex={has && dot ? -1 : undefined} className={className ? `relative scroll-mt-44 outline-none ${className}` : "relative scroll-mt-44 outline-none"}>
      {has && dot ? (
        <BlinkingDot at="part" loud={loud} blinking={blinking} className="absolute top-5 right-4 sm:right-5" label={dotLabel({ count: shown.length, loud, blinking, lines: shown.map((i) => i.line) })} />
      ) : null}
      {children}
    </div>
  );
}

/** How many news lines a list names when they sit on its other pages. */
const ELSEWHERE_MAX = 3;

/**
 * News whose rows are not on the page of the list being shown (an old order refunded, a product further down): one
 * line each, the newest first, with its dot, and a tap opens it. Nothing when every row with news is on this page.
 */
export function NewsElsewhere({ tab, shown, onOpen, within, title = "New on other pages" }: { tab: string; shown: string[]; onOpen: (row: string) => void; within?: string[]; title?: string }) {
  const { data } = useNews();
  const here = new Set(shown);
  // within keeps a list to its own rows when its tab holds other lists too (System's jobs beside its queue).
  const mine = within ? new Set(within) : null;
  const rows = new Map<string, NewsItem>();
  for (const i of data?.items ?? []) if (i.tab === tab && !here.has(i.row) && (!mine || mine.has(i.row)) && !rows.has(i.row)) rows.set(i.row, i);
  if (rows.size === 0) return null;
  const first = [...rows.values()].slice(0, ELSEWHERE_MAX);
  return (
    <div className="mb-4 grid gap-1">
      <p className="tracking-label text-[0.6rem] uppercase text-muted-foreground">{title}</p>
      <ul className="grid">
        {first.map((i) => (
          <li key={i.row}>
            <button type="button" onClick={() => onOpen(i.row)} className="inline-flex min-h-11 items-center gap-2 text-left text-sm text-foreground underline-offset-4 hover:underline sm:min-h-9">
              {i.line}
              <RowDot tab={tab} row={i.row} />
            </button>
          </li>
        ))}
      </ul>
      {rows.size > first.length ? <p className="text-xs text-muted-foreground">{`And ${rows.size - first.length} more. Mark all seen clears them.`}</p> : null}
    </div>
  );
}

/** Mark all seen, at the top of a tab's page, when that tab holds news for this person. */
export function MarkAllSeen({ tab }: { tab: string }) {
  const { data } = useNews();
  const all = useSeenAll();
  const m = tabMarks(data).get(tab);
  if (!m) return null;
  return (
    <Button type="button" variant="ghost" className="h-11 px-3 text-sm sm:h-9" disabled={all.isPending} onClick={() => all.mutate(tab)}>
      Mark all seen ({m.count})
    </Button>
  );
}

/** Tells a screen reader, once and politely, about each new piece of loud news that arrives while Mission Control is open. */
export function NewsAnnouncer() {
  const { data } = useNews();
  const known = useRef<Set<string> | null>(null);
  const [said, setSaid] = useState("");
  useEffect(() => {
    if (!data) return;
    const now = new Set(data.items.map((i) => `${i.kind}:${i.key}`));
    if (known.current) {
      const fresh = data.items.filter((i) => i.loud && !known.current?.has(`${i.kind}:${i.key}`));
      if (fresh.length > 0) setSaid(fresh.map((i) => i.line).join(". "));
    }
    known.current = now;
  }, [data]);
  return (
    <p aria-live="polite" className="sr-only">
      {said}
    </p>
  );
}

/** The dot on the phone's menu button when any tab holds news, and the polite announcer for loud news. */
export function MenuNews() {
  const { data } = useNews();
  const marks = [...tabMarks(data).values()];
  const count = marks.reduce((n, m) => n + m.count, 0);
  return (
    <>
      {count > 0 ? (
        <BlinkingDot
          loud={marks.some((m) => m.loud)}
          blinking={marks.some((m) => m.blinking)}
          className="pointer-events-none absolute top-2.5 right-2.5 md:hidden"
          label={`${count} new in the menu`}
        />
      ) : null}
      <NewsAnnouncer />
    </>
  );
}
