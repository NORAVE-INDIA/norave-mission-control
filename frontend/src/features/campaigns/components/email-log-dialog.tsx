"use client";

import Link from "next/link";
import { memo, useState } from "react";

import { Pagination } from "@/components/shared/pagination";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";

import { type CampaignEmail, type LogEntry, useSendLog } from "../api/emails";

/** What happened to one person's email, in plain words, from the store's status and reason. */
export function logText(e: Pick<LogEntry, "status" | "reason" | "at">): string {
  const at = e.at ? formatStamp(e.at) : "";
  switch (e.status) {
    case "sent":
      return at ? `Sent ${at}` : "Sent";
    case "queued":
      return at ? `Waiting, goes from ${at}` : "Waiting";
    case "sending":
      return "Going now";
    case "unknown":
      return "Sent, the mail service gave no clear answer";
    case "failed":
      return "The mail service refused it";
    case "skipped":
      if (e.reason === "said_no") return "Not sent, they said no to offers since";
      if (e.reason === "called_off") return "Not sent, the email was stopped";
      return "Not sent, no email address to send to";
  }
  return "Not known";
}

const Row = memo(function Row({ e }: { e: LogEntry }) {
  return (
    <li className="flex flex-col gap-0.5 px-3 py-2">
      <p className="truncate text-sm font-medium">
        {e.name || "No name"}
        <Link href={`/people?open=${encodeURIComponent(e.customer_id)}`} className="ml-2 text-xs font-normal text-muted-foreground underline underline-offset-4">
          Open in People
        </Link>
      </p>
      <p className="truncate text-xs text-muted-foreground">{e.email}</p>
      <p className="text-xs">
        {logText(e)}
        {e.unsub_at ? `. Unsubscribed ${formatStamp(e.unsub_at)}` : ""}
      </p>
    </li>
  );
});

function LogSkeleton() {
  return (
    <ul aria-hidden className="divide-y divide-border border border-border">
      {[0, 1, 2, 3, 4].map((i) => (
        <li key={i} className="flex flex-col gap-1.5 px-3 py-2.5">
          <Skeleton className={`h-4 ${skeletonWidth(i)}`} />
          <Skeleton className={`h-3 ${skeletonWidth(i + 2)}`} />
        </li>
      ))}
    </ul>
  );
}

/** Who an email went to and what happened to each (15d), the latest first, addresses partly hidden. Owners and admins. */
export function EmailLogDialog({ campaignId, email, onOpenChange }: { campaignId: string; email: CampaignEmail | null; onOpenChange: (o: boolean) => void }) {
  const [page, setPage] = useState(1);
  const [shown, setShown] = useState(email?.id ?? null);
  // Another email opened: start at its first page.
  if ((email?.id ?? null) !== shown) {
    setShown(email?.id ?? null);
    setPage(1);
  }
  const log = useSendLog(campaignId, email?.id ?? null, page);
  const items = log.data?.items ?? [];
  const size = log.data?.page_size ?? 20;

  return (
    <Dialog open={email !== null} onOpenChange={(o) => onOpenChange(o)}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader className="pr-8">
          <DialogTitle className="font-display text-lg leading-snug">Who got {email?.subject ?? "it"}</DialogTitle>
          <DialogDescription>Emails are partly hidden here. People shows them in full.</DialogDescription>
        </DialogHeader>
        {log.isPending ? (
          <LogSkeleton />
        ) : log.isError ? (
          <p role="alert" className="text-sm text-danger">
            {errorMessage(log.error)}
          </p>
        ) : items.length === 0 ? (
          <p className="text-sm text-muted-foreground">The store has not started on it yet.</p>
        ) : (
          <div className="-mx-4 flex flex-col sm:mx-0">
            <ul className="divide-y divide-border border-y border-border sm:border">
              {items.map((e) => (
                <Row key={e.id} e={e} />
              ))}
            </ul>
            <Pagination page={page} size={size} total={log.data?.total ?? 0} sizes={[size]} onPageChange={setPage} onSizeChange={() => undefined} />
          </div>
        )}
        <DialogFooter>
          <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => onOpenChange(false)}>
            Close
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
