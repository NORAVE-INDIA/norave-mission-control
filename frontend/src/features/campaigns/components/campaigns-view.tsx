"use client";

import { Flag, ImageOff, Plus } from "lucide-react";
import { memo } from "react";

import { DebouncedSearch } from "@/components/shared/debounced-search";
import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useSession } from "@/features/auth/components/session-provider";
import { MarkAllSeen, NewsElsewhere, RowDot } from "@/features/news/components/news-bits";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { type Campaign, STATE_LABEL, datesText, useCampaign, useCampaigns } from "../api/campaigns";
import { CampaignSheet, NO_EDIT } from "./campaign-sheet";

const GRID = "grid gap-4 sm:grid-cols-2 xl:grid-cols-3";

function piecesText(n: number): string {
  return n === 0 ? "No pieces" : n === 1 ? "1 piece" : `${n} pieces`;
}

const CampaignCard = memo(function CampaignCard({ campaign, onOpen }: { campaign: Campaign; onOpen: (id: string) => void }) {
  const on = campaign.state === "live" || campaign.state === "scheduled";
  return (
    <li>
      <button
        type="button"
        onClick={() => onOpen(campaign.id)}
        className="group grid w-full gap-3 text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
      >
        <span className="relative block aspect-video w-full overflow-hidden bg-surface-strong ring-1 ring-border">
          {campaign.thumb_url ? (
            // Served from the media bucket, already cut to 16:9.
            // eslint-disable-next-line @next/next/no-img-element
            <img src={campaign.thumb_url} alt="" width={960} height={540} loading="lazy" decoding="async" className="size-full object-cover transition-opacity duration-150 ease-out group-hover:opacity-90" />
          ) : (
            <span className="flex size-full items-center justify-center text-muted-foreground">
              <ImageOff aria-hidden strokeWidth={1.25} className="size-6" />
            </span>
          )}
        </span>
        <span className="grid gap-1">
          <span className="flex items-baseline justify-between gap-3">
            <span className="flex min-w-0 items-center gap-2">
              <span className="truncate text-sm font-medium text-foreground group-hover:underline">{campaign.title}</span>
              <RowDot tab="/campaigns" row={campaign.id} />
            </span>
            <span className={cn("shrink-0 text-xs tracking-label uppercase", on ? "text-foreground" : "text-muted-foreground")}>{STATE_LABEL[campaign.state]}</span>
          </span>
          <span className="truncate text-xs text-muted-foreground">
            {datesText(campaign)}, {piecesText(campaign.piece_count).toLowerCase()}
          </span>
        </span>
      </button>
    </li>
  );
});

/** Loading cards that mirror the real ones. */
export function CampaignsSkeleton() {
  return (
    <ul aria-busy aria-label="Loading" className={GRID}>
      {Array.from({ length: 6 }, (_, i) => (
        <li key={i} className="grid gap-3">
          <Skeleton className="aspect-video w-full" />
          <div className="grid gap-1.5">
            <Skeleton className={cn("h-4", skeletonWidth(i))} />
            <Skeleton className={cn("h-3", skeletonWidth(i + 3))} />
          </div>
        </li>
      ))}
    </ul>
  );
}

/** The open campaign, read whole (pieces and prompt) before its sheet shows. */
function OpenCampaign({ id, editable, onClose, onMissing }: { id: string; editable: boolean; onClose: () => void; onMissing: () => void }) {
  const one = useCampaign(id);
  if (one.data) return <CampaignSheet key={one.data.id} campaign={one.data} editable={editable && one.data.can_edit} onOpenChange={(o) => !o && onClose()} />;
  if (one.error) {
    return (
      <p role="alert" className="mt-4 text-sm text-danger">
        {errorMessage(one.error)}{" "}
        <Button type="button" variant="link" className="h-11 px-0 sm:h-9" onClick={onMissing}>
          Back to the campaigns
        </Button>
      </p>
    );
  }
  return null;
}

/**
 * Campaigns (Phase 15b): each with a title, what it offers, its days, a 16:9 picture, its pieces and a photo prompt
 * written by the Campaign image bot. The open campaign and a new one live in the address (?campaign=, ?new=1), so
 * search and other screens can open one straight away.
 */
export function CampaignsView() {
  const { can } = useSession();
  const editable = can("campaigns.edit");
  const { params, go } = useListParams();
  const q = params.get("q") ?? "";
  const list = useCampaigns(q);
  const open = params.get("campaign");
  const making = params.get("new") === "1";
  const items = list.data?.items ?? [];
  const close = () => go({ campaign: "", new: "" });
  const openOne = (id: string) => go({ campaign: id, new: "" });

  return (
    <>
      <PageHeader
        title="Campaigns"
        description="A sale, a launch or a season: its words, days, picture and pieces in one place, ready for emails and posts."
        action={
          <span className="flex flex-wrap items-center gap-2">
            <MarkAllSeen tab="/campaigns" />
            {editable ? (
              <Button type="button" className="h-11 gap-2 sm:h-9" onClick={() => go({ new: "1", campaign: "" })}>
                <Plus aria-hidden strokeWidth={1.5} />
                New campaign
              </Button>
            ) : null}
          </span>
        }
      />
      {list.data ? <NewsElsewhere tab="/campaigns" shown={items.map((c) => c.id)} onOpen={openOne} /> : null}
      {!editable ? <p className="mb-4 text-sm text-muted-foreground">{NO_EDIT}</p> : null}
      <div className="mb-5 max-w-sm">
        <DebouncedSearch value={q} onCommit={(v) => go({ q: v })} label="Search campaigns by title or code" placeholder="Search title or code" />
      </div>
      {list.isPending ? (
        <CampaignsSkeleton />
      ) : list.error ? (
        <p role="alert" className="text-sm text-danger">{errorMessage(list.error)}</p>
      ) : items.length === 0 ? (
        <div className="border border-border">
          {q ? (
            <EmptyState icon={Flag} title="Nothing matches" text={`No campaign has "${q}" in its title or code.`} />
          ) : (
            <EmptyState icon={Flag} title="No campaigns yet" text={editable ? "Make the first with New campaign." : "Campaigns appear here once an owner, admin or editor makes one."} />
          )}
        </div>
      ) : (
        <ul aria-label="Campaigns" className={GRID}>
          {items.map((c) => (
            <CampaignCard key={c.id} campaign={c} onOpen={openOne} />
          ))}
        </ul>
      )}
      {open ? <OpenCampaign id={open} editable={editable} onClose={close} onMissing={close} /> : null}
      {making && editable && !open ? <CampaignSheet key="new" campaign={null} editable onOpenChange={(o) => !o && close()} onMade={openOne} /> : null}
    </>
  );
}
