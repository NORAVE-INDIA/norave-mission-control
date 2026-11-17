"use client";

import { CopyButton } from "@/components/shared/copy-button";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { formatDateTime } from "@/lib/format";

import type { InviteLink } from "../api/schemas";

/** What the dialog says about the link: emailed to the person, or why it was not and to send it by hand. */
function sentLine(link: InviteLink): string {
  if (link.emailed) return `We emailed this link to ${link.email ?? "them"}. You can copy it here too.`;
  return link.email_note || "Send this link to them yourself.";
}

/** Shows a new invite link once, with Copy. The link is the only way in, so it is easy to grab. */
export function InviteLinkDialog({ link, onClose }: { link: InviteLink | null; onClose: () => void }) {
  return (
    <Dialog open={link !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        {link ? (
          <>
            <DialogHeader className="pr-8">
              <DialogTitle className="font-display text-lg leading-snug">Invite link for {link.full_name}</DialogTitle>
              <DialogDescription>
                {sentLine(link)} It works once and expires on {formatDateTime(new Date(link.expires_at))}.
              </DialogDescription>
            </DialogHeader>
            <div className="flex flex-col gap-2">
              <label htmlFor="invite-link" className="text-sm font-medium">
                Invite link
              </label>
              <Input id="invite-link" readOnly value={link.invite_url} onFocus={(e) => e.currentTarget.select()} className="h-11 bg-surface font-mono text-xs md:text-xs" />
              <CopyButton value={link.invite_url} label="Copy link" className="h-11 w-full sm:h-9" />
            </div>
            <DialogFooter>
              <Button type="button" className="h-11 px-4 sm:h-9" onClick={onClose}>
                Done
              </Button>
            </DialogFooter>
          </>
        ) : null}
      </DialogContent>
    </Dialog>
  );
}
