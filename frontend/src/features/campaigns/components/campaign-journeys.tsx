"use client";

import { Hourglass, Mail, Power, PowerOff, UsersRound, Zap, type LucideIcon } from "lucide-react";
import { createElement, memo, useMemo, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { PxSelect } from "@/components/shared/px-select";
import { StateMark } from "@/components/shared/state-mark";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { NewsPart } from "@/features/news/components/news-bits";
import { errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";
import { cn } from "@/lib/utils";

import { type Journey, NO_CHANGE, NO_SWITCH, previewJourney, useJourneys, useSaveJourney, useSwitchJourney, useTestJourney, waitChoices, waitText } from "../api/journeys";
import { EmailEditor, FIRST_NAME } from "./campaign-email-editor";
import { pacingText } from "./email-send-dialog";

const GRID = "grid gap-4 lg:grid-cols-2";
/** Where the news of emails held or stopped lands (campaigns_held, campaigns_stopped). */
export const SENDING_ROW = "journeys";
const BTN = "h-11 px-3 sm:h-9";
const PLAIN_DETAILS = [FIRST_NAME] as const;
const PRODUCT = { label: "Product", token: "{product}" } as const;
const BATCH_DETAILS = [FIRST_NAME, PRODUCT, { label: "Batch", token: "{batch}" }] as const;
const PRODUCT_DETAILS = [FIRST_NAME, PRODUCT] as const;

const DETAIL_LABEL: Record<string, string> = Object.fromEntries(BATCH_DETAILS.map((d) => [d.token, d.label]));

/** A subject as the team reads it: each detail the store fills in shows by its name, like the editor's chips. */
function SubjectLine({ text }: { text: string }) {
  return text.split(/(\{[a-z_]+\})/).map((part, i) =>
    DETAIL_LABEL[part] ? (
      <span key={i} className="mx-0.5 inline-flex rounded-md border border-border px-1.5 text-xs font-normal text-muted-foreground">
        {DETAIL_LABEL[part]}
      </span>
    ) : (
      part
    ),
  );
}

const count = (n: number) => n.toLocaleString("en-IN");

/** What it did in the last 30 days, in a line. */
export function journeyResults(j: Pick<Journey, "sent" | "waiting" | "unsubscribed">): string {
  if (!j.sent && !j.waiting && !j.unsubscribed) return "Nothing sent in the last 30 days.";
  const parts = [`Last 30 days: sent to ${count(j.sent)}.`];
  if (j.waiting) parts.push(`${count(j.waiting)} waiting.`);
  if (j.unsubscribed) parts.push(`${count(j.unsubscribed)} unsubscribed.`);
  return parts.join(" ");
}

/** A step of the flow: its icon on the line, its label and what happens (E10c: the icon says which step at a glance). */
function FlowStep({ icon, label, children, last = false }: { icon: LucideIcon; label: string; children: React.ReactNode; last?: boolean }) {
  return (
    <li className="grid grid-cols-[1.75rem_1fr] gap-x-3 pb-3 last:pb-0">
      <span aria-hidden className="relative flex justify-center">
        <span className="relative z-10 grid size-7 place-items-center border border-border bg-background text-muted-foreground">
          {createElement(icon, { className: "size-3.5", strokeWidth: 1.5 })}
        </span>
        {last ? null : <span className="absolute top-7 -bottom-3 w-px bg-border" />}
      </span>
      <span className="grid min-w-0 gap-0.5">
        <span className="text-xs tracking-label text-muted-foreground uppercase">{label}</span>
        <span className="text-sm">{children}</span>
      </span>
    </li>
  );
}

type Acts = { onSwitch: (j: Journey) => void; onEdit: (j: Journey) => void; onWait: (j: Journey, hours: number) => void };

const JourneyCard = memo(function JourneyCard({ j, canEdit, canSwitch, busy, acts }: { j: Journey; canEdit: boolean; canSwitch: boolean; busy: boolean; acts: Acts }) {
  const choices = useMemo(() => waitChoices(j).map((h) => ({ value: String(h), label: waitText({ ...j, wait_hours: h }) })), [j]);
  return (
    <li className="flex flex-col gap-4 border border-border p-4">
      <div className="flex items-center justify-between gap-3">
        <h3 className="font-display text-base leading-snug">{j.title}</h3>
        {j.on ? (
          <StateMark icon={Power} tone="good" className="shrink-0">On</StateMark>
        ) : (
          <StateMark icon={PowerOff} tone="off" className="shrink-0">Off</StateMark>
        )}
      </div>
      <ol aria-label={`How ${j.title} works`}>
        <FlowStep icon={Zap} label="When">{j.when}</FlowStep>
        <FlowStep icon={Hourglass} label="Wait">
          {j.max_wait > 0 && canEdit ? (
            <PxSelect label={`Wait before the ${j.title} email`} value={String(j.wait_hours)} items={choices} disabled={busy} onChange={(v) => acts.onWait(j, Number(v))} className="h-11 w-44 sm:h-9" />
          ) : (
            waitText(j)
          )}
        </FlowStep>
        <FlowStep icon={UsersRound} label="Only to">{j.who}</FlowStep>
        <FlowStep icon={Mail} label="Email" last>
          <span className="font-medium break-words">
            <SubjectLine text={j.words.subject} />
          </span>
        </FlowStep>
      </ol>
      <div className="grid gap-1 text-xs text-muted-foreground">
        <p>{journeyResults(j)}</p>
        {j.on && j.on_since ? <p>On since {formatStamp(j.on_since)}.</p> : null}
        {j.updated_by ? <p>Last changed by {j.updated_by}, {formatStamp(j.updated_at)}.</p> : null}
      </div>
      {canEdit || canSwitch ? (
        <div className="mt-auto flex flex-wrap gap-2">
          {canSwitch ? (
            <Button type="button" variant={j.on ? "outline" : "default"} className={BTN} disabled={busy} onClick={() => acts.onSwitch(j)}>
              {j.on ? "Turn off" : "Turn on"}
            </Button>
          ) : null}
          {canEdit ? (
            <Button type="button" variant="outline" className={BTN} disabled={busy} onClick={() => acts.onEdit(j)}>
              Change the email
            </Button>
          ) : null}
        </div>
      ) : null}
    </li>
  );
});

/** Loading cards that mirror the real ones. */
export function JourneysSkeleton() {
  return (
    <ul aria-busy aria-label="Loading" className={GRID}>
      {Array.from({ length: 9 }, (_, i) => (
        <li key={i} className="grid gap-3 border border-border p-4">
          <Skeleton className={cn("h-5", skeletonWidth(i))} />
          {[0, 1, 2, 3].map((k) => (
            <Skeleton key={k} className={cn("h-4", skeletonWidth(i + k + 1))} />
          ))}
          <Skeleton className="h-11 w-32 sm:h-9" />
        </li>
      ))}
    </ul>
  );
}

/** One journey's email being written; it saves with the wait the journey has now. */
function JourneyEditor({ j, onClose }: { j: Journey; onClose: () => void }) {
  const save = useSaveJourney();
  const test = useTestJourney(j.kind);
  const fetcher = useMemo(() => previewJourney(j.kind), [j.kind]);
  return (
    <EmailEditor
      id={j.kind}
      heading={`${j.title} email`}
      initial={j.words}
      defaults={j.defaults}
      details={j.batch ? BATCH_DETAILS : j.review || j.piece ? PRODUCT_DETAILS : PLAIN_DETAILS}
      opens={j.batch || j.piece ? "the product's page" : j.review ? "the buyer's order, where they write the review" : ""}
      ai="campaign.journey"
      bodyHint={
        j.batch
          ? "Bold, italic, links and lists work. Each shopper sees their own first name, the product and its batch. The button opens the product's page."
          : j.review
            ? "Bold, italic, links and lists work. Each buyer sees their own first name and the first piece of their order they have not reviewed. The button opens their order."
            : j.piece
              ? "Bold, italic, links and lists work. Each shopper sees their own first name and the product, with its size where they asked for one. The button opens the product's page."
              : "Bold, italic, links and lists work. Each shopper sees their own first name."
      }
      previewTitle={`${j.title} email`}
      fetcher={fetcher}
      save={{
        pending: save.isPending,
        error: save.error,
        reset: save.reset,
        run: (draft, done, settled) => save.mutate({ ...draft, kind: j.kind, wait_hours: j.wait_hours, updated_at: j.updated_at }, { onSuccess: done, onSettled: settled }),
      }}
      saveLabel="Save email"
      test={{ pending: test.isPending, error: test.error, sentTo: test.isSuccess ? test.data.sent_to : null, tested: test.variables ?? null, reset: test.reset, run: test.mutate }}
      onClose={onClose}
    />
  );
}

/**
 * Journeys (15f, the review request 8d): emails that go on their own when a batch opens, a size is
 * back, a saved piece costs less, on a birthday (G3), when a checkout is left unpaid, a buyer has been away or an order
 * was delivered.
 * Each card shows its flow (When, Wait, Only to, Email) and what it sent in the last 30 days. Editors change the words
 * and the wait; owners and admins switch a journey on or off.
 */
export function CampaignJourneys() {
  const list = useJourneys();
  const toggle = useSwitchJourney();
  const wait = useSaveJourney();
  const [switching, setSwitching] = useState<Journey | null>(null);
  const [editing, setEditing] = useState<string | null>(null);
  const saveWait = wait.mutate;
  // Stable, so a card redraws only when its own journey changes.
  const acts = useMemo<Acts>(
    () => ({ onSwitch: setSwitching, onEdit: (j) => setEditing(j.kind), onWait: (j, hours) => saveWait({ ...j.words, kind: j.kind, wait_hours: hours, updated_at: j.updated_at }) }),
    [saveWait],
  );

  if (list.isPending) return <JourneysSkeleton />;
  if (list.isError) {
    return (
      <div className="flex flex-wrap items-center gap-2">
        <p role="alert" className="text-sm text-danger">
          {errorMessage(list.error)}
        </p>
        <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void list.refetch()}>
          Try again
        </Button>
      </div>
    );
  }
  const d = list.data;
  const busy = toggle.isPending || wait.isPending;
  const limits = [d.can_edit ? "" : NO_CHANGE, d.can_switch ? "" : NO_SWITCH].filter(Boolean).join(" ");

  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-pretty text-muted-foreground">
        These emails go on their own once switched on. A person gets each one at most once for each batch, each time they asked to be told, each unpaid order, each time away, each delivered order or each birthday, and one welcome.
      </p>
      {limits ? <p className="text-sm text-muted-foreground">{limits}</p> : null}
      {wait.error ? (
        <p role="alert" className="text-sm text-danger">
          {errorMessage(wait.error)}
        </p>
      ) : null}
      <ul aria-label="Journeys" className={GRID}>
        {d.items.map((j) =>
          editing === j.kind ? (
            <li key={j.kind} className="lg:col-span-2">
              <JourneyEditor j={j} onClose={() => setEditing(null)} />
            </li>
          ) : (
            <JourneyCard
              key={j.kind}
              // While a new wait saves, the card shows it at once instead of the old one.
              j={wait.isPending && wait.variables.kind === j.kind ? { ...j, wait_hours: wait.variables.wait_hours } : j}
              canEdit={d.can_edit && editing === null} canSwitch={d.can_switch} busy={busy} acts={acts} />
          ),
        )}
      </ul>
      <NewsPart row={SENDING_ROW} part="sending" className="grid gap-1">
        <p className="text-xs text-pretty text-muted-foreground">{pacingText(d.daily_share)}</p>
        {d.team_only ? <p className="text-xs text-pretty text-muted-foreground">This is not the live store, so only the team&apos;s addresses get these emails.</p> : null}
      </NewsPart>
      <ConfirmDialog
        open={switching !== null}
        onOpenChange={(o) => {
          if (o || toggle.isPending) return;
          toggle.reset();
          setSwitching(null);
        }}
        title={switching ? `${switching.on ? "Turn off" : "Turn on"} ${switching.title}?` : ""}
        description={
          switching?.on
            ? "No new emails start from it. Those already handed to the store still go."
            : switching?.kind === "win_back"
              ? "From now on its email goes on its own, to buyers already away that long too."
              : switching?.kind === "back_in_stock"
                ? "From now on its email goes on its own. People already waiting are told when stock comes in after this."
                : "From now on its email goes on its own. Nothing goes for what happened before it was switched on."
        }
        confirmLabel={switching?.on ? "Turn off" : "Turn on"}
        pendingLabel={switching?.on ? "Turning off" : "Turning on"}
        pending={toggle.isPending}
        destructive={switching?.on ?? false}
        error={toggle.error ? errorMessage(toggle.error) : null}
        onConfirm={() => switching && toggle.mutate({ kind: switching.kind, on: !switching.on }, { onSuccess: () => setSwitching(null) })}
      />
    </div>
  );
}
