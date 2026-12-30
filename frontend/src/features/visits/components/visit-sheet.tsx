"use client";

import Link from "next/link";
import {
  Heart,
  ArrowUpDown, BellPlus, BookOpen, CircleMinus, ExternalLink, Eye, FileText, GalleryHorizontal, History, Images, Info, KeyRound,
  LayoutGrid, LogIn, LogOut, Rows3, Ruler, Search, Shirt, ShoppingBag, SlidersHorizontal, Smartphone, UserRoundPlus, UserRoundX, type LucideIcon,
} from "lucide-react";

import { DetailSheet } from "@/components/shared/detail-sheet";
import { Timeline, TimelineSkeleton } from "@/components/shared/timeline";
import { errorMessage } from "@/lib/api/client";
import { formatClockSeconds, formatDateTime } from "@/lib/format";

import { useSession } from "@/features/auth/components/session-provider";
import { usePersonOfVisit } from "@/features/people/api/hooks";

import { useVisit } from "../api/hooks";
import type { Visit, VisitEvent } from "../api/schemas";
import { deviceLabel, lengthText, pagesText, placeText, sideLabel, sourceLabel } from "../lib/visits";

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <div className="grid gap-0.5">
      <dt className="tracking-label text-[0.65rem] uppercase text-muted-foreground">{label}</dt>
      <dd className="text-sm text-foreground">{value}</dd>
    </div>
  );
}

const EVENT_ICONS: Record<string, LucideIcon> = {
  page_view: FileText,
  product_view: Eye,
  collection_view: LayoutGrid,
  shop_view: LayoutGrid,
  tile_open: LayoutGrid,
  load_more: Rows3,
  search: Search,
  filter: SlidersHorizontal,
  sort: ArrowUpDown,
  size_pick: Ruler,
  size_guide_open: Ruler,
  saved_piece: Heart,
  photo_swipe: Images,
  look_open: BookOpen,
  rail_open: GalleryHorizontal,
  recent_open: History,
  pair_open: Shirt,
  app_card: Smartphone,
  link_out: ExternalLink,
  list_join: BellPlus,
  signup: BellPlus,
  bag_add: ShoppingBag,
  bag_change: ShoppingBag,
  bag_remove: CircleMinus,
  account_signed_up: UserRoundPlus,
  account_signed_up_code: UserRoundPlus,
  account_signed_in: LogIn,
  account_signed_in_code: LogIn,
  account_signed_in_password: LogIn,
  account_signed_out: LogOut,
  account_password_set: KeyRound,
  account_deleted: UserRoundX,
  notice: Info,
};

/** One visit as connected steps: an icon and a sentence for everything the person did, oldest first. */
export function VisitTimeline({ events }: { events: VisitEvent[] }) {
  if (events.length === 0) return <p className="text-sm text-muted-foreground">Nothing was recorded for this visit yet.</p>;
  const items = events.map((e, i) => ({ key: `${e.at}-${i}`, icon: EVENT_ICONS[e.name], title: e.text, meta: formatClockSeconds(new Date(e.at)) }));
  return <Timeline label="What this visit did" items={items} />;
}

export function VisitTimelineSkeleton() {
  return <TimelineSkeleton />;
}

function Summary({ visit }: { visit: Visit }) {
  return (
    <dl className="grid grid-cols-2 gap-x-4 gap-y-4 border-b border-border p-4 sm:p-5">
      <Fact label="Came from" value={visit.campaign ? `${sourceLabel(visit.source)}, ${visit.campaign}` : sourceLabel(visit.source)} />
      <Fact label="Place" value={placeText(visit)} />
      <Fact label="Device" value={deviceLabel(visit.device)} />
      <Fact label="Opened" value={sideLabel(visit.side)} />
      <Fact label="Pages" value={pagesText(visit.pages)} />
      <Fact label="Time on the store" value={lengthText(visit.seconds)} />
      <Fact label="Visitor" value={visit.returning_visitor ? "Been here before" : "First time seen"} />
    </dl>
  );
}

/** A visit opened from a list: what it was, then the timeline. */
export function VisitSheet({ id, onClose, hidePersonLink = false }: { id: string | null; onClose: () => void; /** Set when the visit is opened from that person's own panel, where the link would lead nowhere. */ hidePersonLink?: boolean }) {
  const detail = useVisit(id);
  const { can } = useSession();
  // A visit that belongs to a person links to them, for people allowed to look at people.
  const person = usePersonOfVisit(id, can("people.view") && !hidePersonLink).data?.person_id ?? null;
  const visit = detail.data?.visit;
  return (
    <DetailSheet open={id !== null} onOpenChange={(o) => !o && onClose()} title={visit ? `Visit from ${sourceLabel(visit.source)}` : "Visit"} description={visit ? formatDateTime(new Date(visit.started_at)) : undefined}>
      {detail.error ? (
        <p role="alert" className="p-4 text-sm text-danger sm:p-5">{errorMessage(detail.error)}</p>
      ) : visit ? (
        <>
          <Summary visit={visit} />
          {person && !hidePersonLink ? (
            <p className="border-b border-border px-4 py-3 text-sm text-foreground sm:px-5">
              This visit belongs to a person on a list.{" "}
              <Link href={`/people?open=${encodeURIComponent(person)}`} className="underline underline-offset-4">
                See the person
              </Link>
            </p>
          ) : null}
          <div className="p-4 sm:p-5">
            <h3 className="mb-4 text-sm font-medium text-foreground">What they did</h3>
            <VisitTimeline events={detail.data?.events ?? []} />
          </div>
        </>
      ) : (
        <div className="p-4 sm:p-5">
          <VisitTimelineSkeleton />
        </div>
      )}
    </DetailSheet>
  );
}
