"use client";

import { CalendarClock, CalendarDays, CalendarX2, Flag, ImageOff, PencilLine, Plus, Radio, Route, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { memo, useEffect } from "react";

import { DebouncedSearch } from "@/components/shared/debounced-search";
import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { StateMark, type Tone } from "@/components/shared/state-mark";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { Tabs, TabsList, TabsTab } from "@/components/ui/tabs";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useSession } from "@/features/auth/components/session-provider";
import { MarkAllSeen, NewsElsewhere, RowDot } from "@/features/news/components/news-bits";
import { thisMonth } from "@/lib/month";
import { cn } from "@/lib/utils";

import { type Campaign, type CampaignState, STATE_LABEL, datesText, useCampaigns } from "../api/campaigns";
import { CampaignCalendar } from "./campaign-calendar";
import { CampaignJourneys, SENDING_ROW } from "./campaign-journeys";
import { NO_EDIT } from "./campaign-form";
import { CampaignSheet } from "./campaign-sheet";

const GRID = "grid gap-4 sm:grid-cols-2 xl:grid-cols-3";

function piecesText(n: number): string {
  return n === 0 ? "No pieces" : n === 1 ? "1 piece" : `${n} pieces`;
}

// Live is the good state; scheduled is waiting for its day; a draft and an ended campaign are quiet (E10c).
const STATE_LOOK: Record<CampaignState, { icon: LucideIcon; tone: Tone }> = {
  draft: { icon: PencilLine, tone: "off" },
  scheduled: { icon: CalendarClock, tone: "wait" },
  live: { icon: Radio, tone: "good" },
  ended: { icon: CalendarX2, tone: "off" },
};

const TAB_ICON = "size-3.5";

const CampaignCard = memo(function CampaignCard({ campaign }: { campaign: Campaign }) {
  return (
    <li>
      <Link href={`/campaigns/${encodeURIComponent(campaign.id)}`} className="group grid w-full gap-3 text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50">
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
          <span className="flex items-center justify-between gap-3">
            <span className="flex min-w-0 items-center gap-2">
              <span className="truncate text-sm font-medium text-foreground group-hover:underline">{campaign.title}</span>
              <RowDot tab="/campaigns" row={campaign.id} />
            </span>
            <StateMark icon={STATE_LOOK[campaign.state].icon} tone={STATE_LOOK[campaign.state].tone} className="shrink-0">
              {STATE_LABEL[campaign.state]}
            </StateMark>
          </span>
          <span className="truncate text-xs text-muted-foreground">
            {datesText(campaign)}, {piecesText(campaign.piece_count).toLowerCase()}
          </span>
        </span>
      </Link>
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

/**
 * Campaigns (Phase 15b): each with a title, what it offers, its days, a 16:9 picture, its pieces and a photo prompt
 * written by the Campaign image bot. Each campaign has its own page (/campaigns/<id>); a new one is made in a sheet
 * (?new=1) and then opens on its page. Old links with ?campaign= go to the page too. The Calendar tab (15e,
 * ?tab=calendar&month=2026-12) shows each month's campaign days and emails, and the member's Google Calendar link. The
 * Journeys tab (15f, ?tab=journeys) holds the emails that go on their own.
 */
export function CampaignsView() {
  const { can } = useSession();
  const editable = can("campaigns.edit");
  const router = useRouter();
  const { params, go } = useListParams();
  const q = params.get("q") ?? "";
  const list = useCampaigns(q);
  const open = params.get("campaign");
  const making = params.get("new") === "1";
  const items = list.data?.items ?? [];
  const asked = params.get("tab");
  const tab = asked === "calendar" || asked === "journeys" ? asked : "campaigns";
  const calendar = tab === "calendar";
  const askedMonth = params.get("month") ?? "";
  const month = /^\d{4}-(0[1-9]|1[0-2])$/.test(askedMonth) ? askedMonth : thisMonth();
  const openOne = (id: string) => router.push(`/campaigns/${encodeURIComponent(id)}`);
  // News of emails held or stopped is not a campaign: it opens the Journeys tab's sending line.
  const openNews = (row: string) => (row === SENDING_ROW ? go({ tab: "journeys" }) : openOne(row));
  useEffect(() => {
    if (open) router.replace(`/campaigns/${encodeURIComponent(open)}`);
  }, [open, router]);

  return (
    <>
      <PageHeader
        title="Campaigns"
        description="A sale, a launch or a season: its words, days, picture and pieces in one place, ready for emails and posts."
        action={
          <span className="flex flex-wrap items-center gap-2">
            <MarkAllSeen tab="/campaigns" />
            {editable ? (
              <Button type="button" className="h-11 gap-2 sm:h-9" onClick={() => go({ new: "1" })}>
                <Plus aria-hidden strokeWidth={1.5} />
                New campaign
              </Button>
            ) : null}
          </span>
        }
      />
      <Tabs value={tab} onValueChange={(v) => go({ tab: v === "campaigns" ? "" : String(v), month: "" })}>
        <TabsList aria-label="Campaign views" className="mb-4">
          <TabsTab value="campaigns" className="gap-1.5">
            <Flag aria-hidden className={TAB_ICON} strokeWidth={1.5} />
            Campaigns
          </TabsTab>
          <TabsTab value="calendar" className="gap-1.5">
            <CalendarDays aria-hidden className={TAB_ICON} strokeWidth={1.5} />
            Calendar
          </TabsTab>
          <TabsTab value="journeys" className="gap-1.5">
            <Route aria-hidden className={TAB_ICON} strokeWidth={1.5} />
            Journeys
          </TabsTab>
        </TabsList>
      </Tabs>
      {calendar ? (
        <CampaignCalendar month={month} onMonth={(m) => go({ month: m === thisMonth() ? "" : m })} />
      ) : tab === "journeys" ? (
        <CampaignJourneys />
      ) : (
        <>
          {list.data ? <NewsElsewhere tab="/campaigns" shown={items.map((c) => c.id)} onOpen={openNews} /> : null}
          {!editable ? <p className="mb-4 text-sm text-muted-foreground">{NO_EDIT}</p> : null}
          <div className="mb-5 max-w-sm">
            <DebouncedSearch value={q} onCommit={(v) => go({ q: v })} label="Search campaigns by title or code" placeholder="Search title or code" />
          </div>
          {list.isPending ? (
            <CampaignsSkeleton />
          ) : list.error ? (
            <LoadFailed icon={Flag} title="The campaigns did not load" error={list.error} onRetry={() => void list.refetch()} />
          ) : items.length === 0 ? (
            <div className="border border-border">
              {q ? (
                <EmptyState
                  icon={Flag}
                  title="Nothing matches"
                  text={`No campaign has "${q}" in its title or code.`}
                  action={
                    <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => go({ q: "" })}>
                      Show every campaign
                    </Button>
                  }
                />
              ) : (
                <EmptyState icon={Flag} title="No campaigns yet" text={editable ? "Make the first with New campaign." : "Campaigns appear here once an owner, admin or editor makes one."} />
              )}
            </div>
          ) : (
            <ul aria-label="Campaigns" className={GRID}>
              {items.map((c) => (
                <CampaignCard key={c.id} campaign={c} />
              ))}
            </ul>
          )}
        </>
      )}
      {making && editable && !open ? (
        <CampaignSheet
          onOpenChange={(o) => !o && go({ new: "" })}
          onMade={(id) => {
            // The sheet leaves the address first, so Back from the new page returns to the list, not an empty form.
            go({ new: "" });
            openOne(id);
          }}
        />
      ) : null}
    </>
  );
}
