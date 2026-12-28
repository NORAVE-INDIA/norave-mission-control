"use client";

import { Bot, History, Search, Sparkles, X } from "lucide-react";
import { memo, useEffect, useRef } from "react";

import { BarList, BarListSkeleton } from "@/components/charts/bar-list";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { DateRangeField } from "@/features/visits/components/date-range-field";
import { StatStrip } from "@/features/visits/components/stat-strip";
import { parseRange, pickOf, rangeError } from "@/features/visits/lib/visits";
import { env } from "@/lib/env";
import { formatDateTime } from "@/lib/format";
import { cn } from "@/lib/utils";

import { type SearchReading, useSearchLog } from "../api/search-log";
import { groqLine, partsText, readerText, readText, rulesLine, SHOWS, storeSearchHref, wrongBars } from "../lib/search-log";

const LABEL = "tracking-label text-[0.65rem] uppercase text-muted-foreground";

/** What the list shows when a bar is chosen, said above it. */
const SHOWING: Record<string, string> = {
  nothing: "Searches that found nothing",
  let_go: "Searches that let a wish go",
  closed: "Searches after a chip was closed",
  rules: "Searches AI could not read",
};

/**
 * The Shop search log (owner, 11 Dec 2026), under the Shop search bot: how many searches shoppers sent, how many AI
 * read, why the store's own rules read the rest, and the ones that went wrong. A bar opens its searches below; each
 * search opens the store's search for the same words. Read only, for everyone who may open the bot.
 */
export function SearchLog() {
  const card = useRef<HTMLElement>(null);
  const { params, go } = useListParams();
  const range = parseRange(params);
  const show = pickOf(params.get("show"), SHOWS) || "all";
  const log = useSearchLog(range.from, range.to, show);
  const t = log.data?.totals;
  const items = log.data?.items;
  const rules = t ? rulesLine(t) : "";
  const groq = t ? groqLine(t) : "";
  // Opened from the search bar (/ai-bots/shop_search#search-log): the card shows only once the bot has loaded, so the
  // browser's own jump has already passed.
  useEffect(() => {
    if (window.location.hash === "#search-log") card.current?.scrollIntoView({ block: "start" });
  }, []);

  return (
    <section ref={card} id="search-log" aria-labelledby="search-log-title" className="mt-4 grid scroll-mt-20 gap-5 border border-border bg-background p-4 sm:p-5">
      <header className="grid gap-1.5">
        <h2 id="search-log-title" className="flex items-center gap-2 font-display text-lg text-foreground">
          <History aria-hidden strokeWidth={1.5} className="size-4 text-muted-foreground" />
          Searches shoppers sent
        </h2>
        <p className="text-sm text-muted-foreground">Every search a shopper sent, typed or spoken, and how the store read it. AI reads the ones of three words or more, the store reads the short ones itself and mends their spelling. Closing a chip sends the search again, so it counts again. Kept for six months, never with a phone number, an email or who searched.</p>
      </header>
      <DateRangeField value={range} onChange={(r) => go({ from: r.from, to: r.to })} />
      {log.error ? (
        <p role="alert" className="text-sm text-danger">
          {rangeError(log.error)}
        </p>
      ) : (
        <>
          <StatStrip
            items={[
              { label: "Searches sent", icon: Search, value: t?.searches },
              { label: "Read by AI", icon: Sparkles, value: t?.by_ai },
              { label: "Asked Groq", icon: Bot, value: t?.groq_calls },
            ]}
          />
          {groq || rules ? <p className="text-sm text-muted-foreground">{[groq, rules].filter(Boolean).join(" ")}</p> : null}
          <div className="grid gap-2">
            <p className={LABEL}>What went wrong</p>
            {t ? (
              <BarList label="Searches that went wrong" items={wrongBars(t)} selected={show === "all" ? undefined : show} onSelect={(k) => go({ show: k === show ? "" : k })} />
            ) : (
              <BarListSkeleton />
            )}
          </div>
          <div className="grid gap-1">
            <div className="flex min-h-11 flex-wrap items-center justify-between gap-2">
              <p className={LABEL}>{SHOWING[show] ?? "Newest searches"}</p>
              {show !== "all" ? (
                <Button type="button" variant="outline" className="h-11 gap-1.5 sm:h-8" onClick={() => go({ show: "" })}>
                  <X aria-hidden strokeWidth={1.5} />
                  Show every search
                </Button>
              ) : null}
            </div>
            {!items ? (
              <SearchRowsSkeleton />
            ) : items.length === 0 ? (
              <p className="border-t border-border py-4 text-sm text-muted-foreground">{show === "all" ? "No searches sent on these days." : "None on these days."}</p>
            ) : (
              <ul aria-busy={log.isPlaceholderData} className={cn(log.isPlaceholderData && "opacity-60")}>
                {items.map((r) => (
                  <SearchRow key={r.id} r={r} />
                ))}
              </ul>
            )}
            {items?.length === 50 ? <p className="pt-2 text-xs text-muted-foreground">The newest 50. Pick fewer days to see older ones.</p> : null}
          </div>
        </>
      )}
    </section>
  );
}

/** One search sent: the words (opening the store's search for them), when, what was read, who read it and how many pieces. */
const SearchRow = memo(function SearchRow({ r }: { r: SearchReading }) {
  const read = readText(r.understood);
  const letGo = partsText(r.understood.dropped);
  const closed = partsText(r.closed);
  const found = r.results ? `${r.results.toLocaleString("en-IN")} ${r.results === 1 ? "piece" : "pieces"}` : "Nothing found";
  return (
    <li className="grid gap-1 border-t border-border py-3">
      <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
        {r.words ? (
          <a href={storeSearchHref(env.NEXT_PUBLIC_STORE_URL, r.words)} target="_blank" rel="noopener noreferrer" className="min-w-0 break-words text-sm text-foreground underline-offset-4 hover:underline">
            “{r.words}”
          </a>
        ) : (
          <span className="text-sm text-muted-foreground">Words not kept, they held a phone number or an email</span>
        )}
        <span className="shrink-0 text-xs text-muted-foreground tabular-nums">{formatDateTime(new Date(r.at))}</span>
      </div>
      <p className="text-xs text-muted-foreground">
        {r.words ? (read ? `Read as ${read}. ` : "Read nothing to search for. ") : ""}
        {readerText(r)}. {found}.
      </p>
      {letGo || closed ? (
        <p className="text-xs text-muted-foreground">{[letGo && `Let go of ${letGo} to find pieces.`, closed && `The shopper closed ${closed}.`].filter(Boolean).join(" ")}</p>
      ) : null}
    </li>
  );
});

/** The searches while they load, in the same shape. */
function SearchRowsSkeleton() {
  return (
    <ul aria-hidden>
      {Array.from({ length: 4 }, (_, i) => (
        <li key={i} className="grid gap-2 border-t border-border py-3">
          <div className="flex justify-between gap-3">
            <Skeleton className={cn("h-4", skeletonWidth(i))} />
            <Skeleton className="h-3 w-28" />
          </div>
          <Skeleton className={cn("h-3", skeletonWidth(i + 2))} />
        </li>
      ))}
    </ul>
  );
}
