"use client";

import { ArrowLeft, Bot as BotIcon } from "lucide-react";
import Link from "next/link";
import { useId, useState } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { LabelRow } from "@/components/shared/restore-default";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatDateIst } from "@/lib/format";
import { cn } from "@/lib/utils";

import { type AiField, type Bot, useBots, useSaveBot } from "../api/bots";
import { BotTestPanel, ElsewhereBotTest, triedElsewhere } from "./bot-test-panel";
import { PromptEditor, unknownVars } from "./prompt-editor";
import { SearchLog } from "./search-log";

/**
 * One AI bot (Phase D, Df, after Ardoise's bot page): its instructions on the left (coloured variables, a Variables
 * menu, Write and Preview, On or Off, Save, Restore default) and a Test on the right that runs the words in the box.
 * Owners and admins edit and test; everyone else reads.
 */
export function BotDetail({ botKey }: { botKey: string }) {
  const { data, isPending, error } = useBots();
  const bot = data?.items.find((b) => b.key === botKey);
  return (
    <>
      <Link href="/ai-bots" className="mb-2 inline-flex min-h-11 items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground sm:min-h-8">
        <ArrowLeft aria-hidden strokeWidth={1.5} className="size-4" />
        AI bots
      </Link>
      {error ? (
        <p role="alert" className="text-sm text-danger">
          The bot could not load. Please try again.
        </p>
      ) : isPending ? (
        <BotDetailSkeleton />
      ) : !bot ? (
        <p className="text-sm text-muted-foreground">There is no such bot. Choose one from AI bots.</p>
      ) : (
        // One workbench per bot; a save elsewhere reaches it when nothing here is unsaved (see BotWorkbench).
        <BotWorkbench key={bot.key} bot={bot} fields={data.fields} />
      )}
    </>
  );
}

function BotWorkbench({ bot, fields }: { bot: Bot; fields: AiField[] }) {
  const id = useId();
  const save = useSaveBot();
  const [prompt, setPrompt] = useState(bot.prompt);
  const [base, setBase] = useState(bot.prompt);
  const [said, setSaid] = useState("");
  const [problem, setProblem] = useState("");
  // Saved elsewhere: take the new words when nothing here is unsaved.
  if (bot.prompt !== base && prompt === base) {
    setBase(bot.prompt);
    setPrompt(bot.prompt);
  }
  const dirty = prompt.trim() !== base.trim();
  const off = !bot.can_edit || save.isPending;
  const strangers = unknownVars(prompt, bot.vars);
  const run = (body: { prompt?: string; enabled?: boolean }, done: string) => {
    setSaid("");
    setProblem("");
    save.mutate(
      { key: bot.key, ...body },
      {
        onSuccess: (b) => {
          setBase(b.prompt);
          if (body.prompt !== undefined || !dirty) setPrompt(b.prompt);
          setSaid(done);
        },
        onError: (e) => setProblem(e instanceof ApiError && e.fields?.prompt ? e.fields.prompt : errorMessage(e)),
      },
    );
  };
  return (
    <>
      <PageHeader title={bot.name} description={bot.description} />
      <div className="grid items-start gap-4 lg:grid-cols-2">
        <section aria-labelledby={`${id}-ins`} className="grid gap-4 border border-border bg-background p-4 sm:p-5">
          <header className="flex flex-wrap items-start justify-between gap-3">
            <h2 id={`${id}-ins`} className="flex items-center gap-2 font-display text-lg text-foreground">
              <BotIcon aria-hidden strokeWidth={1.5} className="size-4 text-muted-foreground" />
              Instructions
            </h2>
            <div className="flex items-center gap-2">
              <Switch id={`${id}-on`} checked={bot.enabled} disabled={off} onCheckedChange={(on) => run({ enabled: on }, on ? "On. It follows these words." : "Off. It follows its built-in words.")} />
              <label htmlFor={`${id}-on`} className="text-sm text-foreground">
                {bot.enabled ? "On" : "Off"}
              </label>
            </div>
          </header>
          {!bot.can_edit ? <p className="text-sm text-muted-foreground">Owners and admins change and test the AI bots.</p> : null}
          <div className="grid gap-2">
            <LabelRow
              htmlFor={`${id}-prompt`}
              label="Words the bot follows"
              className="text-[0.6875rem] tracking-[0.18em] text-muted-foreground uppercase"
              restore={bot.can_edit && bot.builtin ? { value: bot.builtin, current: prompt, onRestore: setPrompt, disabled: off } : undefined}
            />
            <PromptEditor id={`${id}-prompt`} value={prompt} vars={bot.vars} readOnly={off} invalid={!!problem} onChange={setPrompt} />
          </div>
          <p className="text-xs text-muted-foreground">
            {bot.updated_by ? `Changed by ${bot.updated_by} on ${formatDateIst(new Date(bot.updated_at))}. ` : ""}
            {!bot.enabled ? "Off, so it uses the built-in words." : bot.edited ? "Uses your own words." : "Uses the built-in words."} The house rules always apply on top.
          </p>
          {bot.can_edit ? (
            <div className="flex flex-wrap items-center gap-3">
              <Button type="button" className="h-11 sm:h-9" disabled={!dirty || save.isPending || strangers.length > 0} onClick={() => run({ prompt }, "Saved. The next draft follows these words.")}>
                {save.isPending ? "Saving" : "Save"}
              </Button>
              <p role="status" className={cn("text-sm", problem ? "text-danger" : "text-muted-foreground")}>
                {problem || said || (dirty ? "Unsaved changes. Test them before saving." : "")}
              </p>
            </div>
          ) : null}
        </section>
        {bot.can_edit ? triedElsewhere(bot.key) ? <ElsewhereBotTest botKey={bot.key} /> : <BotTestPanel bot={bot} prompt={prompt} fields={fields} /> : null}
      </div>
      {/* The Shop search bot shows how the store read the searches shoppers sent (owner, 11 Dec 2026). */}
      {bot.key === "shop_search" ? <SearchLog /> : null}
    </>
  );
}

export function BotDetailSkeleton() {
  return (
    <div className="grid gap-4 lg:grid-cols-2" aria-busy aria-label="Loading">
      {[0, 1].map((i) => (
        <div key={i} className="grid gap-3 border border-border p-4 sm:p-5">
          <Skeleton className={cn("h-5", i ? "w-1/3" : "w-2/5")} />
          <Skeleton className="h-3 w-3/5" />
          <Skeleton className="h-48 w-full" />
        </div>
      ))}
    </div>
  );
}
