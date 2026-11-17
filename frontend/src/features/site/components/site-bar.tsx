"use client";

import { History, Upload } from "lucide-react";

import { Button } from "@/components/ui/button";

type Props = {
  dirty: boolean;
  saving: boolean;
  hasDraft: boolean;
  canEdit: boolean;
  canPublish: boolean;
  problem: string | null;
  /** Why Publish is off, in a sentence, or null when it can be used. */
  publishReason: string | null;
  onSave: () => void;
  onDiscard: () => void;
  onPublish: () => void;
  onHistory: () => void;
  /** Room for a button beside Version history. The pages editor puts "Preview on the store" here. */
  previewSlot?: React.ReactNode;
};

/** The bar stuck to the bottom: whether it is saved, then Save draft, Discard, Publish and Version history. */
export function SiteBar({ dirty, saving, hasDraft, canEdit, canPublish, problem, publishReason, onSave, onDiscard, onPublish, onHistory, previewSlot }: Props) {
  const text = problem ?? (saving ? "Saving" : dirty ? "Unsaved changes" : hasDraft ? "Saved. Not on the store yet." : "Saved");
  return (
    <div className="sticky bottom-0 z-20 -mx-4 border-t border-border bg-background/95 px-4 py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] backdrop-blur-md sm:-mx-6 sm:px-6 lg:-mx-8 lg:px-8">
      <div className="mx-auto flex max-w-7xl flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <p role="status" aria-live="polite" className={problem ? "text-sm text-danger" : "text-sm text-muted-foreground"}>
          {text}
        </p>
        <div className="flex flex-wrap gap-2">
          {previewSlot}
          <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" onClick={onHistory}>
            <History aria-hidden strokeWidth={1.5} />
            Version history
          </Button>
          {canEdit ? (
            <>
              <Button type="button" variant="outline" className="h-11 flex-1 px-4 sm:h-9 sm:flex-none" disabled={saving || (!dirty && !hasDraft)} onClick={onDiscard}>
                Discard
              </Button>
              <Button type="button" variant="outline" className="h-11 flex-1 px-4 sm:h-9 sm:flex-none" disabled={saving || !dirty} onClick={onSave}>
                {saving ? "Saving" : "Save draft"}
              </Button>
            </>
          ) : null}
          {canPublish ? (
            <Button type="button" className="h-11 flex-1 px-4 sm:h-9 sm:flex-none" disabled={saving || publishReason !== null} title={publishReason ?? undefined} aria-describedby={publishReason ? "site-publish-reason" : undefined} onClick={onPublish}>
              <Upload aria-hidden strokeWidth={1.5} />
              Publish
              {publishReason ? <span id="site-publish-reason" className="sr-only">{publishReason}</span> : null}
            </Button>
          ) : null}
        </div>
      </div>
    </div>
  );
}
