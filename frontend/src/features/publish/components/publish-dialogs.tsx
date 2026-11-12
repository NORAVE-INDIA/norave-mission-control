"use client";

import { useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { DiffView } from "@/components/shared/diff-view";
import { PublishDialog } from "@/components/shared/publish-dialog";
import { VersionHistorySheet } from "@/components/shared/version-history-sheet";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { useRequestKey } from "@/features/catalog/lib/request-key";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useDiff, usePublishAction, type PublishAction } from "../api/hooks";
import type { ReadinessItem, RestoreResult } from "../api/schemas";
import type { Ask, PublishFacts } from "../lib/facts";
import { NOUN } from "../lib/target";

type Props = {
  facts: PublishFacts;
  ask: Ask | null;
  onClose: () => void;
  /** Takes the person to what is missing. */
  onJump: (item: ReadinessItem) => void;
  /** Plain words about what just happened, for the editor to show. */
  onDone: (message: string) => void;
  onRestored: (result: RestoreResult) => void;
  /** Something changed underneath (STALE_VERSION): the editor asks the person to reload. */
  onStale: () => void;
};

/** Words for the four confirm questions. One table, so a sentence is a one line change. */
const CONFIRM: Record<"unpublish" | "archive" | "unarchive" | "discard", { action: PublishAction; title: string; text: (noun: string) => string; label: string; pending: string; done: (name: string) => string; destructive?: boolean }> = {
  unpublish: { action: "unpublish", title: "Unpublish", text: (n) => `It leaves the store at once and goes back to a draft. Its text, prices and stock are kept, and the web address stays reserved for this ${n}.`, label: "Unpublish", pending: "Unpublishing", done: (n) => `${n} is no longer on the store.` },
  archive: { action: "archive", title: "Archive", text: (n) => `It leaves the store at once and cannot be edited until you unarchive it. Nothing is deleted from this ${n}.`, label: "Archive", pending: "Archiving", done: (n) => `${n} is archived.` },
  unarchive: { action: "unarchive", title: "Unarchive", text: () => "It comes back as a draft. It is not on the store until you publish it.", label: "Unarchive", pending: "Working", done: (n) => `${n} is a draft again.` },
  discard: { action: "discard-changes", title: "Discard changes to", text: () => "The changes that are not on the store yet are thrown away. What is live stays as it is.", label: "Discard changes", pending: "Discarding", done: () => "The changes were discarded.", destructive: true },
};

function Confirm({ facts, kind, onClose, onDone, onStale }: { facts: PublishFacts; kind: keyof typeof CONFIRM; onClose: () => void; onDone: (m: string) => void; onStale: () => void }) {
  const c = CONFIRM[kind];
  const run = usePublishAction(facts.target, c.action);
  const keyFor = useRequestKey();
  const [error, setError] = useState<string | null>(null);
  const go = () => {
    setError(null);
    const body = facts.lock ?? { version: facts.version };
    run.mutate(
      { key: keyFor(body), body },
      {
        onSuccess: () => {
          onClose();
          onDone(c.done(facts.name));
        },
        onError: (e) => {
          if (e instanceof ApiError && e.code === "STALE_VERSION") {
            onClose();
            onStale();
          } else setError(errorMessage(e));
        },
      },
    );
  };
  return <ConfirmDialog open onOpenChange={(o) => !o && !run.isPending && onClose()} title={`${c.title} ${facts.name}?`} description={c.text(NOUN[facts.target.kind])} confirmLabel={c.label} pendingLabel={c.pending} pending={run.isPending} error={error} destructive={c.destructive} onConfirm={go} />;
}

function Changes({ facts, onClose }: { facts: PublishFacts; onClose: () => void }) {
  const diff = useDiff(facts.target, "live", "draft", true);
  return (
    <DetailSheet open onOpenChange={(o) => !o && onClose()} title="Changes not on the store yet" description={facts.name}>
      <div className="px-4 py-3 sm:px-5">
        {diff.isPending ? (
          <div aria-busy aria-label="Loading the changes" className="grid gap-3">
            {[0, 1, 2, 3].map((i) => <Skeleton key={i} className={cn("h-5", skeletonWidth(i))} />)}
          </div>
        ) : diff.isError ? (
          <p role="alert" className="text-sm text-danger">{errorMessage(diff.error)}</p>
        ) : (
          <DiffView changes={diff.data.changes} unchangedCount={diff.data.unchanged_count} />
        )}
      </div>
    </DetailSheet>
  );
}

const RESTORE_NOTE = {
  product: "Restore brings back text and images. Prices, stock and variants are not changed.",
  collection: "Restore brings back text, the cover and the products in it.",
  site: undefined,
} as const;

/** All the questions behind the publish button and menu. Mounted always, shows one at a time. */
export function PublishDialogs({ facts, ask, onClose, onJump, onDone, onRestored, onStale }: Props) {
  const { can } = useSession();
  return (
    <>
      <PublishDialog
        open={ask === "publish"}
        onOpenChange={(o) => !o && onClose()}
        target={facts.target}
        readiness={facts.readiness}
        lock={facts.lock ?? { version: facts.version }}
        publishedVersion={facts.status === "active" ? Math.max(1, facts.publishedVersion) : facts.publishedVersion}
        onJump={onJump}
        onPublished={() => onDone(`${facts.name} is published.`)}
        onRefused={onStale}
      />
      {ask === "unpublish" || ask === "archive" || ask === "unarchive" || ask === "discard" ? <Confirm key={ask} facts={facts} kind={ask} onClose={onClose} onDone={onDone} onStale={onStale} /> : null}
      {ask === "changes" ? <Changes facts={facts} onClose={onClose} /> : null}
      <VersionHistorySheet open={ask === "history"} onOpenChange={(o) => !o && onClose()} target={facts.target} canRestore={can("publish.restore")} entityVersion={facts.version} restoreNote={RESTORE_NOTE[facts.target.kind]} onRestored={onRestored} />
    </>
  );
}
