"use client";

import Link from "next/link";
import { memo, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { DebouncedSearch } from "@/components/shared/debounced-search";
import { Pagination } from "@/components/shared/pagination";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";

import { type CampaignPerson, useCampaignPeople, useRemovePerson } from "../api/people";

function nameOf(p: CampaignPerson): string {
  return p.name || "No name";
}

const PersonRow = memo(function PersonRow({ p, onRemove }: { p: CampaignPerson; onRemove: (p: CampaignPerson) => void }) {
  const contact = [p.email, p.phone].filter(Boolean).join(", ");
  return (
    <li className="flex items-center justify-between gap-3 px-3 py-2">
      <div className="min-w-0">
        <p className="truncate text-sm font-medium">
          {nameOf(p)}
          {p.norave_person ? (
            <Link href={`/people?open=${encodeURIComponent(p.customer_id)}`} className="ml-2 text-xs font-normal text-muted-foreground underline underline-offset-4">
              Shops with NORAVÉ
            </Link>
          ) : null}
        </p>
        <p className="truncate text-xs text-muted-foreground">{contact}</p>
        <p className="truncate text-xs text-muted-foreground">{p.source === "file" ? `File: ${p.source_label}` : p.source_label}</p>
      </div>
      <Button type="button" variant="ghost" className="h-11 shrink-0 px-3 sm:h-9" aria-label={`Remove ${nameOf(p)}`} onClick={() => onRemove(p)}>
        Remove
      </Button>
    </li>
  );
});

function ListSkeleton() {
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

/**
 * Who is on a campaign (15c), newest first, with each email and number partly hidden: People shows them in full. A
 * person taken off here stays on our lists and in People.
 */
export function PeopleListDialog({ campaignId, open, onOpenChange }: { campaignId: string; open: boolean; onOpenChange: (o: boolean) => void }) {
  const [q, setQ] = useState("");
  const [page, setPage] = useState(1);
  const [removing, setRemoving] = useState<CampaignPerson | null>(null);
  const list = useCampaignPeople(campaignId, q, page, open);
  const remove = useRemovePerson(campaignId);
  const items = list.data?.items ?? [];
  const size = list.data?.page_size ?? 20;
  // Someone took people off in another tab and this page is past the end now: back to the first.
  if (list.data && items.length === 0 && page > 1) setPage(1);

  return (
    <Dialog open={open} onOpenChange={(o) => onOpenChange(o)}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader className="pr-8">
          <DialogTitle className="font-display text-lg leading-snug">Who is on this campaign</DialogTitle>
          <DialogDescription>Emails and numbers are partly hidden here. People shows them in full.</DialogDescription>
        </DialogHeader>
        <DebouncedSearch
          value={q}
          label="Search people on this campaign"
          placeholder="Name, email or number"
          onCommit={(v) => {
            setQ(v);
            setPage(1);
          }}
        />
        {list.isPending ? (
          <ListSkeleton />
        ) : list.isError ? (
          <p role="alert" className="text-sm text-danger">
            {errorMessage(list.error)}
          </p>
        ) : items.length === 0 ? (
          <p className="text-sm text-muted-foreground">{q ? "Nobody on this campaign matches." : "Nobody is on this campaign."}</p>
        ) : (
          <div className="-mx-4 flex flex-col sm:mx-0">
            <ul className="divide-y divide-border border-y border-border sm:border">
              {items.map((p) => (
                <PersonRow key={p.id} p={p} onRemove={setRemoving} />
              ))}
            </ul>
            <Pagination page={page} size={size} total={list.data?.total ?? 0} sizes={[size]} onPageChange={setPage} onSizeChange={() => undefined} />
          </div>
        )}
        <DialogFooter>
          <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => onOpenChange(false)}>
            Close
          </Button>
        </DialogFooter>
        <ConfirmDialog
          open={removing !== null}
          onOpenChange={(o) => {
            if (o || remove.isPending) return;
            remove.reset();
            setRemoving(null);
          }}
          title={removing ? `Take ${nameOf(removing)} off this campaign?` : ""}
          description="They leave only this campaign. They stay on our lists and in People."
          confirmLabel="Remove"
          pendingLabel="Removing"
          pending={remove.isPending}
          destructive
          error={remove.error ? errorMessage(remove.error) : null}
          onConfirm={() =>
            removing &&
            remove.mutate(removing.id, {
              onSuccess: (a) => {
                setRemoving(null);
                // The last person on the last page leaves: go back a page.
                if (items.length === 1 && page > 1) setPage(page - 1);
                if (a.total === 0) onOpenChange(false);
              },
            })
          }
        />
      </DialogContent>
    </Dialog>
  );
}
