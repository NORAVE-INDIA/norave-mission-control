"use client";

import { useIsMutating } from "@tanstack/react-query";
import { Cpu } from "lucide-react";
import Link from "next/link";
import { memo, useId, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { PxSelect, type SelectOption } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatDateIst } from "@/lib/format";
import { cn } from "@/lib/utils";

import { chooseModelKey, type GroqModel, type ModelChoice, useChooseModel, useModels } from "../api/models";

/** How much a model reads at once, in words: about three quarters of a word per token, rounded to the thousand. */
export function readsAbout(tokens: number): string {
  if (tokens <= 0) return "";
  const words = Math.max(1000, Math.round((tokens * 0.75) / 1000) * 1000);
  return `reads about ${words.toLocaleString("en-IN")} words at once`;
}

/** When Groq added a model, or "" when Groq did not say (a zero date). */
function addedOn(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) || d.getUTCFullYear() < 2000 ? "" : `added ${formatDateIst(d)}`;
}

/** The menu's rows: Groq's models with their details, plus the saved model when Groq's list no longer has it. */
export function modelOptions(choices: GroqModel[], item: ModelChoice): SelectOption[] {
  const rows: SelectOption[] = choices.map((m) => ({
    value: m.id,
    label: m.id === item.default ? `${m.id} (default)` : m.id,
    description: [m.maker, readsAbout(m.context), addedOn(m.added)].filter(Boolean).join(" · "),
  }));
  if (!choices.some((m) => m.id === item.model)) rows.unshift({ value: item.model, label: item.model, description: "Not on Groq's list now" });
  return rows;
}

/**
 * Settings, AI bots, Models (Phase D, Da): which Groq model writes and which reads bills, chosen from Groq's live list.
 * A model is tried with one small call before it is saved; Use the default asks first and needs no list. Owners and
 * admins choose; everyone else reads the choice.
 */
export function ModelsCard() {
  const { data, isPending, error, refetch, isFetching } = useModels();
  const busy = useIsMutating({ mutationKey: chooseModelKey }) > 0;
  const fixInIntegrations = data?.problem_code === "no_key" || data?.problem_code === "key_refused";
  return (
    <section id="models" aria-labelledby="ai-models-title" className="grid gap-4 border border-border bg-background p-4 sm:p-5">
      <header className="grid gap-1">
        <h2 id="ai-models-title" className="flex items-center gap-2 font-display text-lg text-foreground">
          <Cpu aria-hidden strokeWidth={1.5} className="size-4 text-muted-foreground" />
          Models
        </h2>
        <p className="text-sm text-muted-foreground">The Groq model each AI job uses. A model is tried once before it is saved.</p>
      </header>
      {error && !data ? (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-sm text-danger">
            The models could not load.
          </p>
          <Button type="button" variant="outline" className="h-11 sm:h-8" disabled={isFetching} onClick={() => void refetch()}>
            {isFetching ? "Trying" : "Try again"}
          </Button>
        </div>
      ) : isPending ? (
        <ModelsSkeleton />
      ) : (
        <>
          {!data.can_edit ? <p className="text-sm text-muted-foreground">Owners and admins choose the models.</p> : null}
          {data.can_edit && data.problem ? (
            <div role="status" className="flex flex-wrap items-center gap-3 text-sm text-muted-foreground">
              <span>{data.problem} Choosing another model waits until Groq&apos;s list loads.</span>
              {fixInIntegrations ? (
                <Link href="/integrations" className="inline-flex min-h-11 items-center text-foreground underline underline-offset-4 sm:min-h-0">
                  Open Integrations
                </Link>
              ) : (
                <Button type="button" variant="outline" className="h-11 sm:h-8" disabled={isFetching} onClick={() => void refetch()}>
                  {isFetching ? "Trying" : "Try again"}
                </Button>
              )}
            </div>
          ) : null}
          <div className="grid divide-y divide-border border-t border-border">
            {data.items.map((item) => (
              <ModelRow key={item.purpose} item={item} choices={data.choices} canEdit={data.can_edit} listReady={!data.problem} busy={busy} />
            ))}
          </div>
        </>
      )}
    </section>
  );
}

type RowProps = { item: ModelChoice; choices: GroqModel[]; canEdit: boolean; listReady: boolean; busy: boolean };

const ModelRow = memo(function ModelRow({ item, choices, canEdit, listReady, busy }: RowProps) {
  const id = useId();
  const choose = useChooseModel();
  const [trying, setTrying] = useState("");
  // The confirmation belongs to the model it was said about: a change made elsewhere clears it.
  const [said, setSaid] = useState<{ text: string; model: string } | null>(null);
  const [problem, setProblem] = useState("");
  const [asking, setAsking] = useState(false);
  const run = (body: { model?: string; reset?: boolean }, done: string) => {
    setSaid(null);
    setProblem("");
    setTrying(body.model ?? "");
    choose.mutate(
      { purpose: item.purpose, ...body },
      {
        onSuccess: () => {
          setSaid({ text: done, model: body.model ?? item.default });
          setAsking(false);
        },
        onError: (e) => {
          setProblem(e instanceof ApiError && e.fields?.model ? e.fields.model : errorMessage(e));
          setAsking(false);
        },
        onSettled: () => setTrying(""),
      },
    );
  };
  const isDefault = item.model === item.default;
  const message = problem || (said?.model === item.model ? said.text : "");
  return (
    <div className="grid gap-3 py-4 sm:grid-cols-[minmax(0,14rem)_minmax(0,1fr)] sm:gap-6">
      <div className="min-w-0">
        {canEdit && listReady ? (
          <label htmlFor={`${id}-model`} className="text-sm text-foreground">
            {item.label}
          </label>
        ) : (
          <p id={`${id}-label`} className="text-sm text-foreground">
            {item.label}
          </p>
        )}
        <p className="text-sm text-muted-foreground">{item.what}</p>
      </div>
      <div className="grid min-w-0 gap-2">
        {canEdit && listReady ? (
          <PxSelect
            id={`${id}-model`}
            value={trying || item.model}
            items={modelOptions(choices, item)}
            disabled={busy}
            invalid={!!problem}
            describedBy={`${id}-note`}
            className="h-11 w-full sm:h-9"
            contentClassName="max-h-80"
            onChange={(model) => model !== item.model && run({ model }, `Saved. ${item.label} now uses ${model}.`)}
          />
        ) : (
          <p aria-labelledby={`${id}-label`} className="text-sm text-foreground">
            {item.model}
          </p>
        )}
        <p id={`${id}-note`} aria-live="polite" className="text-xs text-muted-foreground">
          {trying ? `Trying ${trying} with one small call. This takes a few seconds.` : isDefault ? "Uses the default." : `Default: ${item.default}.`}
          {item.updated_by && !trying ? ` Chosen by ${item.updated_by} on ${formatDateIst(new Date(item.updated_at))}.` : ""}
        </p>
        {item.offered === false && !isDefault ? (
          <p className="text-xs text-danger">Groq no longer offers {item.model}, so the default is used. Choose another.</p>
        ) : null}
        {item.default_offered === false ? <p className="text-xs text-danger">Groq no longer offers the default model either. Choose another.</p> : null}
        <div className="flex flex-wrap items-center gap-3">
          {canEdit && !isDefault ? (
            <Button type="button" variant="ghost" className="h-11 sm:h-8" disabled={busy} onClick={() => setAsking(true)}>
              Use the default
            </Button>
          ) : null}
          <p role="status" className={cn("text-sm", problem ? "text-danger" : "text-muted-foreground", !message && "sr-only")}>
            {message}
          </p>
        </div>
      </div>
      <ConfirmDialog
        open={asking}
        onOpenChange={(open) => !choose.isPending && setAsking(open)}
        title="Put the default model back?"
        description={`${item.label} goes back to ${item.default}, the model it started with.`}
        confirmLabel="Use the default"
        pendingLabel="Saving"
        pending={choose.isPending}
        onConfirm={() => run({ reset: true }, `${item.label} uses the default model again.`)}
      />
    </div>
  );
});

export function ModelsSkeleton() {
  return (
    <div role="status" className="grid divide-y divide-border border-t border-border" aria-busy aria-label="Loading">
      {[0, 1].map((i) => (
        <div key={i} className="grid gap-3 py-4 sm:grid-cols-[minmax(0,14rem)_minmax(0,1fr)] sm:gap-6">
          <div className="grid gap-2">
            <Skeleton className={cn("h-4", skeletonWidth(i))} />
            <Skeleton className={cn("h-3", skeletonWidth(i + 2))} />
          </div>
          <div className="grid gap-2">
            <Skeleton className="h-11 w-full sm:h-9" />
            <Skeleton className={cn("h-3", skeletonWidth(i + 4))} />
          </div>
        </div>
      ))}
    </div>
  );
}
