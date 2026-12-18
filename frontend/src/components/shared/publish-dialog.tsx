"use client";

import { AlertTriangle, CheckCircle2 } from "lucide-react";
import { useId, useState } from "react";

import { DiffView } from "@/components/shared/diff-view";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { Input } from "@/components/ui/input";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useRequestKey } from "@/features/catalog/lib/request-key";
import { usePublishAction, useDiff } from "@/features/publish/api/hooks";
import { readinessFromError, type ReadinessItem } from "@/features/publish/api/schemas";
import { NOUN, type Target } from "@/features/publish/lib/target";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

export const NOTE_MAX = 200;

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  target: Target;
  /** What the editor knows is missing now. A refusal from the server replaces it. */
  readiness: readonly ReadinessItem[];
  /** The version (product, collection) or revision (site) the person was looking at. */
  lock: { version?: number; revision?: number };
  /** Zero when this has never been published, so there is no "live" copy to compare with. */
  publishedVersion: number;
  /** Takes the person to what is missing. The dialog closes first. */
  onJump: (item: ReadinessItem) => void;
  onPublished: () => void;
  /** Called with a stale or similar refusal the editor answers itself (STALE_VERSION). */
  onRefused?: (e: ApiError) => void;
};

/** Opens the question with a fresh state each time, so the idempotency key and the note start clean. */
export function PublishDialog(props: Props) {
  return props.open ? <Body {...props} /> : null;
}

function Items({ items, warning, onPick }: { items: readonly ReadinessItem[]; warning?: boolean; onPick: (i: ReadinessItem) => void }) {
  return (
    <>
      {items.map((i) => (
        <li key={i.code}>
          <a
            href={`#${i.section}`}
            onClick={(e) => {
              e.preventDefault();
              onPick(i);
            }}
            className={cn("flex min-h-11 items-start gap-2 py-2 text-sm underline-offset-4 hover:underline focus-visible:underline sm:min-h-8 sm:py-1", warning ? "text-muted-foreground" : "font-medium text-foreground")}
          >
            <AlertTriangle aria-hidden strokeWidth={1.5} className={cn("mt-0.5 size-4 shrink-0", warning ? "text-muted-foreground" : "text-danger")} />
            <span>{i.message}</span>
          </a>
        </li>
      ))}
    </>
  );
}

function Summary({ target, enabled }: { target: Target; enabled: boolean }) {
  const diff = useDiff(target, "live", "draft", enabled);
  if (!enabled) return <p className="text-sm text-muted-foreground">This is the first time it goes on the store.</p>;
  if (diff.isPending) {
    return (
      <div aria-busy aria-label="Loading the changes" className="grid gap-2">
        {[0, 1, 2].map((i) => (
          <Skeleton key={i} className={cn("h-4", skeletonWidth(i))} />
        ))}
      </div>
    );
  }
  if (diff.isError) return <p className="text-sm text-muted-foreground">The list of changes did not load. You can still publish. {errorMessage(diff.error)}</p>;
  return (
    <div className="max-h-56 overflow-y-auto border border-border px-3">
      <DiffView changes={diff.data.changes} unchangedCount={diff.data.unchanged_count} />
    </div>
  );
}

function Body({ onOpenChange, target, readiness, lock, publishedVersion, onJump, onPublished, onRefused }: Props) {
  const noteId = useId();
  const [note, setNote] = useState("");
  const [refused, setRefused] = useState<ReadinessItem[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  // One key for the same request: a double click or a retry after a lost connection writes once.
  const keyFor = useRequestKey();
  const publish = usePublishAction(target, "publish");
  const items = refused ?? readiness;
  const required = items.filter((i) => i.level === "required");
  const warnings = items.filter((i) => i.level === "warning");
  const blocked = required.length > 0;
  const tooLong = note.length > NOTE_MAX;

  const jump = (i: ReadinessItem) => {
    onOpenChange(false);
    // After the dialog has closed, so the page can scroll and take focus.
    window.setTimeout(() => onJump(i), 50);
  };

  const submit = () => {
    setError(null);
    const body = { ...lock, ...(note.trim() ? { note: note.trim() } : {}) };
    publish.mutate(
      { key: keyFor(body), body },
      {
        onSuccess: () => {
          onOpenChange(false);
          onPublished();
        },
        onError: (e) => {
          const list = readinessFromError(e);
          if (list.length > 0) setRefused(list);
          else if (e instanceof ApiError && (e.code === "STALE_VERSION" || e.code === "NOTHING_TO_PUBLISH") && onRefused) {
            onOpenChange(false);
            onRefused(e);
          } else setError(errorMessage(e));
        },
      },
    );
  };

  return (
    <FormModal
      open
      onOpenChange={onOpenChange}
      title={`Publish ${NOUN[target.kind]}`}
      description="This puts the saved changes on the store."
      submitLabel="Publish"
      savingLabel="Publishing"
      pending={publish.isPending}
      submitDisabled={blocked || tooLong}
      error={error}
      onSubmit={submit}
    >
      <div className="grid gap-4">
        {blocked ? (
          <section aria-label="Needed before publishing" className="border border-border px-3 py-2">
            <h3 className="text-sm font-medium text-foreground">{required.length === 1 ? "1 thing to do first" : `${required.length} things to do first`}</h3>
            <ul>
              <Items items={required} onPick={jump} />
            </ul>
          </section>
        ) : (
          <p className="flex items-center gap-2 text-sm text-foreground">
            <CheckCircle2 aria-hidden strokeWidth={1.5} className="size-4 text-success" />
            Everything needed is filled in.
          </p>
        )}
        {warnings.length > 0 ? (
          <section aria-label="Notes" className="px-1">
            <ul>
              <Items items={warnings} warning onPick={jump} />
            </ul>
          </section>
        ) : null}
        {blocked ? null : (
          <section aria-label="What changes" className="grid gap-2">
            <h3 className="text-sm font-medium text-foreground">What changes</h3>
            <Summary target={target} enabled={publishedVersion > 0} />
          </section>
        )}
        <FormField id={noteId} label="Note (optional)" error={tooLong ? `Keep the note to ${NOTE_MAX} characters or fewer.` : undefined} hint={<span className="tabular-nums">{note.length} of {NOTE_MAX}</span>}>
          <Input {...fieldProps(noteId, tooLong ? "long" : undefined, true)} value={note} onChange={(e) => setNote(e.target.value)} disabled={publish.isPending} autoComplete="off" placeholder="For example: First release" className="h-11 text-base sm:h-9 sm:text-sm" />
        </FormField>
        {blocked ? <p className="text-xs text-muted-foreground">Publish is off until the items above are done.</p> : null}
      </div>
    </FormModal>
  );
}
