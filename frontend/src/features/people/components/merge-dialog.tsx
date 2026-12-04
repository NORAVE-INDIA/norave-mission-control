"use client";

import { useRef, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { DebouncedSearch } from "@/components/shared/debounced-search";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useAccountSearch, useMergePerson } from "../api/hooks";
import type { Merged, Person } from "../api/schemas";
import { whoText } from "../lib/people";

/** "Merged. 2 lists, 1 choice, 3 visit links moved to the account." */
export function mergedText(m: Merged): string {
  const n = (count: number, one: string, many: string) => `${count} ${count === 1 ? one : many}`;
  const parts = [n(m.lists_moved + m.lists_joined, "list", "lists"), n(m.choices, "choice", "choices"), n(m.visitors, "visit link", "visit links")];
  return `Merged. ${parts.join(", ")} moved to the account${m.phone_moved ? ", with the number" : ""}.`;
}

type Props = {
  person: Person;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** After a merge: the account to show, and what moved. */
  onMerged: (into: string, done: Merged) => void;
};

/**
 * Merge into an account (Phase 6b): a record without an account (a number or email left on Notify me or a signup) is
 * moved into the account of the same person, found by its email, name or number. Owners and admins, with a fresh code.
 */
export function MergeDialog({ person, open, onOpenChange, onMerged }: Props) {
  const [q, setQ] = useState("");
  const [picked, setPicked] = useState<Person | null>(null);
  const found = useAccountSearch(q);
  const merge = useMergePerson();
  // A double click sends one merge: the second click lands before the button turns to Merging.
  const sending = useRef(false);
  const close = (o: boolean) => {
    if (o || merge.isPending) return;
    setQ("");
    setPicked(null);
    merge.reset();
    onOpenChange(false);
  };
  const accounts = (found.data?.people ?? []).filter((p) => p.id !== person.id);

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={close}
      title="Merge into an account"
      description={`Pick the account of the same person. The lists, message choices and visits of ${whoText(person)} move to it, and this record is removed. The account keeps its own email, and its own number if it has one. This cannot be undone.`}
      confirmLabel="Merge"
      pendingLabel="Merging"
      pending={merge.isPending}
      submitDisabled={!picked}
      error={merge.isError ? errorMessage(merge.error) : null}
      onConfirm={() => {
        if (!picked || sending.current) return;
        sending.current = true;
        merge.mutate(
          { from: person.id, into: picked.id },
          {
            onSuccess: (done) => {
              setQ("");
              setPicked(null);
              onMerged(picked.id, done);
            },
            onSettled: () => {
              sending.current = false;
            },
          },
        );
      }}
    >
      <div className="grid gap-3">
        <DebouncedSearch value={q} onCommit={(v) => { setQ(v); setPicked(null); }} label="Find the account" placeholder="Email, name or number" />
        {q.trim().length < 2 ? (
          <p className="text-sm text-muted-foreground">Type at least two letters of the account&apos;s email, name or number.</p>
        ) : found.isPending ? (
          <div aria-hidden className="grid gap-2">
            {[0, 1, 2].map((i) => (
              <Skeleton key={i} className={cn("h-10", skeletonWidth(i))} />
            ))}
          </div>
        ) : found.isError ? (
          <p role="alert" className="text-sm text-danger">{errorMessage(found.error)}</p>
        ) : accounts.length === 0 ? (
          <p className="text-sm text-muted-foreground">No account matches. Only a person with an account can be merged into.</p>
        ) : (
          <ul role="radiogroup" aria-label="Accounts" className="grid gap-1">
            {accounts.map((a) => (
              <li key={a.id}>
                <button
                  type="button"
                  role="radio"
                  aria-checked={picked?.id === a.id}
                  onClick={() => setPicked(a)}
                  className={cn(
                    "flex min-h-11 w-full flex-col items-start rounded-md border px-3 py-2 text-left transition-colors sm:min-h-10",
                    picked?.id === a.id ? "border-foreground bg-muted" : "border-border hover:bg-muted/60",
                  )}
                >
                  <span className="text-sm text-foreground">{a.name || a.email}</span>
                  <span className="text-xs text-muted-foreground">{[a.email, a.phone].filter(Boolean).join(", ")}</span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>
    </ConfirmDialog>
  );
}
