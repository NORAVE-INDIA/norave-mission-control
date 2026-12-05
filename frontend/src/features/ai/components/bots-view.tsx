"use client";

import { Bot as BotIcon } from "lucide-react";
import { memo, useId, useState } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatDateIst } from "@/lib/format";
import { LabelRow } from "@/components/shared/restore-default";
import { cn } from "@/lib/utils";

import { type Bot, useBots, useSaveBot } from "../api/bots";
import { ModelsCard } from "./models-card";

/**
 * Settings, AI bots (Phase 2): the words each AI button follows. Owners and admins change a bot's words, switch it off
 * (its built-in words are used then) or put the built-in words back. The house rules (NORAVÉ with the accent, no
 * places, prices or links) are never here: they are in every call and cannot be switched off.
 */
export function BotsView() {
  const { data, isPending, error } = useBots();
  return (
    <>
      <PageHeader title="AI bots" description="The model and the words each AI job follows. The house rules always apply on top." />
      <div className="mb-4">
        <ModelsCard />
      </div>
      {error ? (
        <p role="alert" className="text-sm text-danger">
          The bots could not load. Please try again.
        </p>
      ) : isPending ? (
        <BotsSkeleton />
      ) : (
        <div className="grid gap-4">
          {data.items[0] && !data.items[0].can_edit ? <p className="text-sm text-muted-foreground">Owners and admins change the AI bots.</p> : null}
          {data.items.map((b) => (
            <BotCard key={b.key} bot={b} />
          ))}
        </div>
      )}
    </>
  );
}

const BotCard = memo(function BotCard({ bot }: { bot: Bot }) {
  const id = useId();
  const save = useSaveBot();
  const [prompt, setPrompt] = useState(bot.prompt);
  const [base, setBase] = useState(bot.prompt);
  const [said, setSaid] = useState("");
  const [problem, setProblem] = useState("");
  // Saved elsewhere (or reset): take the new words when nothing here is unsaved.
  if (bot.prompt !== base && prompt === base) {
    setBase(bot.prompt);
    setPrompt(bot.prompt);
  }
  const dirty = prompt.trim() !== base.trim();
  const off = !bot.can_edit || save.isPending;
  const run = (body: { prompt?: string; enabled?: boolean; reset?: boolean }, done: string) => {
    setSaid("");
    setProblem("");
    save.mutate(
      { key: bot.key, ...body },
      {
        onSuccess: (b) => {
          setBase(b.prompt);
          // A switch change keeps words typed but not saved yet.
          if (body.prompt !== undefined || body.reset || !dirty) setPrompt(b.prompt);
          setSaid(done);
        },
        onError: (e) => setProblem(e instanceof ApiError && e.fields?.prompt ? e.fields.prompt : errorMessage(e)),
      },
    );
  };
  return (
    <section aria-labelledby={`${id}-name`} className="grid gap-3 border border-border bg-background p-4 sm:p-5">
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 id={`${id}-name`} className="flex items-center gap-2 font-display text-lg text-foreground">
            <BotIcon aria-hidden strokeWidth={1.5} className="size-4 text-muted-foreground" />
            {bot.name}
          </h2>
          <p className="text-sm text-muted-foreground">{bot.description}</p>
        </div>
        <div className="flex items-center gap-2">
          <Switch id={`${id}-on`} checked={bot.enabled} disabled={off} onCheckedChange={(on) => run({ enabled: on }, on ? "On. It follows these words." : "Off. It follows its built-in words.")} />
          <label htmlFor={`${id}-on`} className="text-sm text-foreground">
            {bot.enabled ? "On" : "Off"}
          </label>
        </div>
      </header>
      <LabelRow
        htmlFor={`${id}-prompt`}
        label="Instructions"
        className="text-[0.6875rem] tracking-[0.18em] text-muted-foreground uppercase"
        restore={bot.can_edit && bot.builtin ? { value: bot.builtin, current: prompt, onRestore: setPrompt, disabled: off } : undefined}
      />
      <Textarea id={`${id}-prompt`} value={prompt} rows={4} disabled={off} maxLength={4000} aria-invalid={!!problem} onChange={(e) => setPrompt(e.target.value)} className="text-base sm:text-sm" />
      <p className="text-xs text-muted-foreground">
        {bot.key.startsWith("words_") ? <>{"{max}"} becomes the limit of the field being written.</> : <>{"{title_max}"} and {"{description_max}"} become the length limits.</>}
        {bot.updated_by ? ` Changed by ${bot.updated_by} on ${formatDateIst(new Date(bot.updated_at))}.` : ""}
        {!bot.enabled ? " Off, so it uses the built-in words." : bot.edited ? " Uses your own words." : " Uses the built-in words."}
      </p>
      {bot.can_edit ? (
        <div className="flex flex-wrap items-center gap-3">
          <Button type="button" className="h-11 sm:h-9" disabled={!dirty || save.isPending} onClick={() => run({ prompt }, "Saved. The next draft follows these words.")}>
            {save.isPending ? "Saving" : "Save"}
          </Button>
          {said || problem ? (
            <p role="status" aria-live="polite" className={cn("text-sm", problem ? "text-danger" : "text-muted-foreground")}>
              {problem || said}
            </p>
          ) : null}
        </div>
      ) : null}
    </section>
  );
});

export function BotsSkeleton() {
  return (
    <div className="grid gap-4" aria-busy aria-label="Loading">
      {[0, 1, 2, 3].map((i) => (
        <div key={i} className="grid gap-3 border border-border p-4 sm:p-5">
          <Skeleton className={cn("h-5", skeletonWidth(i))} />
          <Skeleton className="h-3 w-3/5" />
          <Skeleton className="h-20 w-full" />
        </div>
      ))}
    </div>
  );
}
