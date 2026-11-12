"use client";

import { Archive, ArchiveRestore, EyeOff, History, Undo2, Upload } from "lucide-react";

import { Button } from "@/components/ui/button";
import { DropdownMenuItem } from "@/components/ui/dropdown-menu";
import { useSession } from "@/features/auth/components/session-provider";

import { allowedAsks, canPublishNow, type Ask, type PublishFacts } from "../lib/facts";

type Props = { facts: PublishFacts; onAsk: (ask: Ask) => void };

/** The main button: Publish. Only for roles that may publish, and only while there is something to publish. */
export function PublishButton({ facts, onAsk }: Props) {
  const { can } = useSession();
  if (!can("publish.run") || facts.deleted || facts.status === "archived") return null;
  const ready = canPublishNow(facts);
  const reason = !ready ? "There are no changes to publish." : facts.dirty ? "Save your changes first, then publish." : undefined;
  return (
    <Button type="button" className="h-11 px-4 sm:h-9" disabled={!ready || facts.dirty} title={reason} aria-describedby={reason ? "publish-reason" : undefined} onClick={() => onAsk("publish")}>
      <Upload aria-hidden strokeWidth={1.5} />
      Publish
      {reason ? <span id="publish-reason" className="sr-only">{reason}</span> : null}
    </Button>
  );
}

const ITEM = "min-h-11 px-2 md:min-h-9";

/** Menu rows for Unpublish, Archive, Unarchive, Discard changes and Version history. Put inside a menu. */
export function PublishMenuItems({ facts, onAsk }: Props) {
  const { can } = useSession();
  const run = can("publish.run");
  return (
    <>
      {allowedAsks(facts).map((ask) => {
        if (ask === "history") {
          return (
            <DropdownMenuItem key={ask} className={ITEM} onClick={() => onAsk("history")}>
              <History aria-hidden strokeWidth={1.5} />
              Version history
            </DropdownMenuItem>
          );
        }
        if (!run) return null;
        const row = ROWS[ask];
        if (!row) return null;
        const Icon = row.icon;
        return (
          <DropdownMenuItem key={ask} className={ITEM} onClick={() => onAsk(ask)}>
            <Icon aria-hidden strokeWidth={1.5} />
            {row.label}
          </DropdownMenuItem>
        );
      })}
    </>
  );
}

const ROWS: Partial<Record<Ask, { label: string; icon: typeof Archive }>> = {
  unpublish: { label: "Unpublish", icon: EyeOff },
  archive: { label: "Archive", icon: Archive },
  unarchive: { label: "Unarchive", icon: ArchiveRestore },
  discard: { label: "Discard changes", icon: Undo2 },
};
