"use client";

import { Dialog as DialogPrimitive } from "@base-ui/react/dialog";
import { X } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";

import { imageCount } from "../lib/files";
import type { UploadItem, UploadSummary } from "../lib/upload-state";
import { UploadRow } from "./upload-row";

type Props = {
  items: UploadItem[];
  summary: UploadSummary;
  onAlt: (key: string, alt: string) => void;
  onRemove: (key: string) => void;
  onSave: () => void;
  onClose: () => void;
};

/** What the footer says about where things stand, in plain words. */
function progressText(s: UploadSummary): string {
  if (s.processing > 0) return `Preparing ${imageCount(s.processing)}`;
  if (s.uploading > 0) return `Uploading ${s.uploading} of ${s.total}`;
  if (s.needAlt > 0) return `Describe ${imageCount(s.needAlt)} to continue`;
  if (s.failed > 0 && s.ready === 0) return `${s.failed} could not be added`;
  return "";
}

/**
 * After files are picked: each one with its preview, upload progress and a required description.
 * A bottom sheet on phones so the buttons sit under the thumb, a centred dialog from tablet up.
 */
export function DescribeDialog({ items, summary, onAlt, onRemove, onSave, onClose }: Props) {
  const busy = summary.processing > 0;
  const finished = summary.ready === 0 && summary.settled;
  const canAdd = summary.settled && summary.ready > 0 && summary.needAlt === 0;
  const text = progressText(summary);

  return (
    <Dialog
      open={items.length > 0}
      disablePointerDismissal={busy}
      onOpenChange={(next, details) => {
        if (next) return;
        if (busy) {
          details.cancel();
          return;
        }
        onClose();
      }}
    >
      <DialogContent
        showCloseButton={false}
        className="top-auto bottom-0 left-0 flex max-h-[92dvh] w-full max-w-full translate-x-0 translate-y-0 flex-col gap-0 overflow-hidden rounded-b-none p-0 max-sm:data-closed:slide-out-to-bottom-8 max-sm:data-open:slide-in-from-bottom-8 sm:top-1/2 sm:bottom-auto sm:left-1/2 sm:max-h-[min(44rem,calc(100dvh-4rem))] sm:max-w-xl sm:-translate-x-1/2 sm:-translate-y-1/2 sm:rounded-xl"
      >
        <header className="flex items-start justify-between gap-3 border-b border-border py-3 pr-2 pl-4 sm:pl-5">
          <div className="flex min-w-0 flex-col gap-0.5">
            <DialogTitle className="font-display text-lg leading-snug">{items.length === 1 ? "Describe this image" : "Describe these images"}</DialogTitle>
            <DialogDescription>Say what is in the photo, for someone who cannot see it.</DialogDescription>
          </div>
          <DialogPrimitive.Close
            disabled={busy}
            aria-label="Close"
            className="flex size-11 shrink-0 items-center justify-center text-muted-foreground transition-colors hover:text-foreground focus-visible:text-foreground disabled:pointer-events-none disabled:opacity-40"
          >
            <X aria-hidden strokeWidth={1.5} className="size-4" />
          </DialogPrimitive.Close>
        </header>
        <ul aria-label="Images to add" className="min-h-0 flex-1 overflow-y-auto overscroll-contain">
          {items.map((item) => (
            <UploadRow key={item.key} item={item} onAlt={onAlt} onRemove={onRemove} locked={busy} />
          ))}
        </ul>
        <footer className="flex flex-col gap-3 border-t border-border bg-background p-4 pb-[max(1rem,env(safe-area-inset-bottom))] sm:flex-row sm:items-center sm:justify-between sm:px-5">
          <p role="status" aria-live="polite" className="min-h-4 text-xs text-muted-foreground tabular-nums">
            {text}
          </p>
          <div className="flex flex-col-reverse gap-2 sm:flex-row">
            <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={busy} onClick={onClose}>
              {finished ? "Close" : "Cancel"}
            </Button>
            {finished ? null : (
              <Button type="button" className="h-11 px-4 sm:h-9" disabled={!canAdd || busy} onClick={onSave}>
                {busy ? "Adding" : summary.ready > 1 ? `Add ${summary.ready} images` : "Add image"}
              </Button>
            )}
          </div>
        </footer>
      </DialogContent>
    </Dialog>
  );
}
