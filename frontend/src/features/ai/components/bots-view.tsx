"use client";

import { BookText, Bot as BotIcon, ChevronRight, PencilLine, PowerOff } from "lucide-react";
import Link from "next/link";
import { memo } from "react";

import { LoadFailed } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { StateMark } from "@/components/shared/state-mark";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { formatDateIst } from "@/lib/format";
import { cn } from "@/lib/utils";

import { type Bot, useBots } from "../api/bots";
import { ModelsCard } from "./models-card";

/**
 * Settings, AI bots: the models each AI job uses, then every bot (Phase D, Df, after Ardoise's bots table). A row
 * opens the bot to read, change and test its words. The house rules (NORAVÉ with the accent, no places, prices or
 * links) are never here: they are in every call and cannot be switched off.
 */
export function BotsView() {
  const { data, isPending, error, refetch } = useBots();
  return (
    <>
      <PageHeader title="AI bots" description="The model and the words each AI job follows. The house rules always apply on top." />
      <div className="mb-4">
        <ModelsCard />
      </div>
      <section aria-labelledby="ai-bots-title" className="border border-border bg-background">
        <header className="grid gap-1 border-b border-border p-4 sm:p-5">
          <h2 id="ai-bots-title" className="flex items-center gap-2 font-display text-lg text-foreground">
            <BotIcon aria-hidden strokeWidth={1.5} className="size-4 text-muted-foreground" />
            Bots
          </h2>
          <p className="text-sm text-muted-foreground">Open a bot to read its words, change them and test them before saving.</p>
        </header>
        {error && !data ? (
          <LoadFailed icon={BotIcon} title="The bots did not load" error={error} onRetry={() => void refetch()} />
        ) : isPending ? (
          <BotsSkeleton />
        ) : (
          <ul className="divide-y divide-border">
            {data.items.map((b) => (
              <BotRow key={b.key} bot={b} />
            ))}
          </ul>
        )}
      </section>
    </>
  );
}

/** Whose words a bot follows: the team's own are good, built-in is the quiet default, off is a problem (E10e). */
function WordsMark({ bot, className }: { bot: Bot; className?: string }) {
  if (!bot.enabled) return <StateMark icon={PowerOff} tone="bad" className={className}>Off</StateMark>;
  if (bot.edited) return <StateMark icon={PencilLine} tone="good" className={className}>Own words</StateMark>;
  return <StateMark icon={BookText} tone="off" className={className}>Built-in words</StateMark>;
}

const BotRow = memo(function BotRow({ bot }: { bot: Bot }) {
  return (
    <li>
      <Link href={`/ai-bots/${encodeURIComponent(bot.key)}`} className="group grid min-h-16 grid-cols-[minmax(0,1fr)_auto] items-center gap-3 px-4 py-3 hover:bg-muted/50 focus-visible:bg-muted/50 sm:px-5">
        <span className="grid min-w-0 gap-0.5">
          <span className="text-sm text-foreground">{bot.name}</span>
          <span className="truncate text-xs text-muted-foreground">{bot.description}</span>
          {/* On a phone the mark sits under the words, so the description keeps its width. */}
          <WordsMark bot={bot} className="mt-1 sm:hidden" />
        </span>
        <span className="flex items-center gap-3">
          <span className="grid justify-items-end gap-1 text-right text-xs text-muted-foreground">
            <WordsMark bot={bot} className="hidden sm:inline-flex" />
            {bot.updated_by ? <span className="hidden sm:inline">{`${bot.updated_by}, ${formatDateIst(new Date(bot.updated_at))}`}</span> : null}
          </span>
          <ChevronRight aria-hidden strokeWidth={1.5} className="size-4 text-muted-foreground group-hover:text-foreground" />
        </span>
      </Link>
    </li>
  );
});

export function BotsSkeleton() {
  return (
    <div className="divide-y divide-border" aria-busy aria-label="Loading">
      {[0, 1, 2, 3, 4].map((i) => (
        <div key={i} className="grid gap-2 px-4 py-4 sm:px-5">
          <Skeleton className={cn("h-4", skeletonWidth(i))} />
          <Skeleton className={cn("h-3", skeletonWidth(i + 2))} />
        </div>
      ))}
    </div>
  );
}
