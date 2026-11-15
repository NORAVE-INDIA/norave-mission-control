"use client";

import { useEffect, useState } from "react";

import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { formatClockSeconds } from "@/lib/format";
import { cn } from "@/lib/utils";

import type { FeedItem } from "../api/schemas";

const SHOWN = 50;
const keyOf = (f: FeedItem) => `${f.at}|${f.visit_id}|${f.text}`;

/** A row that fades in when it arrives after the page loaded. A CSS transition, because the list can be long. */
function FeedRow({ item, fresh }: { item: FeedItem; fresh: boolean }) {
  const [shown, setShown] = useState(!fresh);
  useEffect(() => {
    if (!fresh) return;
    const id = requestAnimationFrame(() => setShown(true));
    return () => cancelAnimationFrame(id);
  }, [fresh]);
  return (
    <li className={cn("flex gap-3 px-4 py-2.5 transition-opacity duration-300 ease-out motion-reduce:transition-none sm:px-5", shown ? "opacity-100" : "opacity-0")}>
      <time dateTime={item.at} className="w-20 shrink-0 text-xs text-muted-foreground tabular-nums sm:w-24">
        {formatClockSeconds(new Date(item.at))}
      </time>
      <span className="min-w-0 text-sm text-foreground">{item.text}</span>
    </li>
  );
}

/** The sentences of what people just did, newest on top. Mount it once the first answer is in. */
export function LiveFeed({ feed }: { feed: FeedItem[] }) {
  // What was already there when the page opened does not fade; anything that arrives later does.
  const [first] = useState(() => new Set(feed.map(keyOf)));
  if (feed.length === 0) return <p className="px-4 py-6 text-sm text-muted-foreground sm:px-5">Nothing has happened in the last little while.</p>;
  return (
    <ul aria-label="What people just did" className="divide-y divide-border">
      {feed.slice(0, SHOWN).map((f) => (
        <FeedRow key={keyOf(f)} item={f} fresh={!first.has(keyOf(f))} />
      ))}
    </ul>
  );
}

export function LiveFeedSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="divide-y divide-border">
      {Array.from({ length: 6 }, (_, i) => (
        <div key={i} className="flex gap-3 px-4 py-3 sm:px-5">
          <Skeleton className="h-3.5 w-16 sm:w-20" />
          <Skeleton className={cn("h-3.5", skeletonWidth(i))} />
        </div>
      ))}
    </div>
  );
}
