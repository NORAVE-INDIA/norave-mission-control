"use client";

import { Button } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";

/** "Published with changes": the live copy is untouched, the edits wait in the working copy. */
export function ChangesBanner({ onView, onDiscard }: { onView: () => void; onDiscard: () => void }) {
  const { can } = useSession();
  return (
    <div role="status" className="flex flex-wrap items-center justify-between gap-3 border border-border bg-surface px-4 py-3 text-sm text-foreground">
      <span>You have changes that are not on the store yet.</span>
      <span className="flex gap-2">
        <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={onView}>
          View changes
        </Button>
        {can("publish.run") ? (
          <Button type="button" variant="ghost" className="h-11 px-4 sm:h-9" onClick={onDiscard}>
            Discard
          </Button>
        ) : null}
      </span>
    </div>
  );
}

/** Shown on an archived product or collection, with the way back. */
export function ArchivedBanner({ noun, onUnarchive }: { noun: string; onUnarchive: () => void }) {
  const { can } = useSession();
  return (
    <div role="status" className="flex flex-wrap items-center justify-between gap-3 border border-border bg-surface px-4 py-3 text-sm text-foreground">
      <span>This {noun} is archived. Unarchive it to edit.</span>
      {can("publish.run") ? (
        <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={onUnarchive}>
          Unarchive
        </Button>
      ) : null}
    </div>
  );
}
