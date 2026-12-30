import { Camera, CircleDashed, CircleHelp, Globe, Keyboard, MapPin, Mars, MessageCircle, Monitor, Pin, Repeat2, Search, Smartphone, Sparkles, Tablet, ThumbsUp, Users, Venus, type LucideIcon } from "lucide-react";

import { IconWords } from "@/components/shared/icon-words";

import type { Visit } from "../api/schemas";
import { deviceLabel, lengthText, pagesText, placeText, sideLabel, SIDES, sourceLabel } from "../lib/visits";

// Keyed by the source's code or its words, as the server sends either (E10c). No brand logos in the icon set, so a
// plain object stands for each place.
const SOURCE_ICONS: Record<string, LucideIcon> = {
  instagram: Camera,
  whatsapp: MessageCircle,
  google: Search,
  bing: Search,
  duckduckgo: Search,
  yahoo: Search,
  facebook: ThumbsUp,
  pinterest: Pin,
  ai: Sparkles,
  "ai assistants": Sparkles,
  direct: Keyboard,
  "typed address": Keyboard,
  "a typed address": Keyboard,
};
export const DEVICE_ICONS: Record<string, LucideIcon> = { phone: Smartphone, tablet: Tablet, computer: Monitor };

/** The icon for where someone came from; another site or a campaign is a globe, nothing known a question mark. */
export function sourceIcon(source: string): LucideIcon {
  const key = source.trim().toLowerCase();
  return SOURCE_ICONS[key] ?? (key && key !== "not known" ? Globe : CircleHelp);
}

/** Where someone came from, as its icon and words. */
export function SourceMark({ source, className }: { source: string; className?: string }) {
  return (
    <IconWords icon={sourceIcon(source)} className={className}>
      {source || "Not known"}
    </IconWords>
  );
}

/** A device as its icon and word. */
export function DeviceMark({ device, className }: { device: string; className?: string }) {
  return (
    <IconWords icon={DEVICE_ICONS[device.trim().toLowerCase()] ?? CircleHelp} className={className}>
      {deviceLabel(device)}
    </IconWords>
  );
}

const SIDE_ICONS = { men: Mars, women: Venus, both: Users, none: CircleDashed } as const;
/** The sides as filter chips, with the icons a product's Made for uses. */
export const SIDE_CHIPS = SIDES.map((o) => ({ ...o, icon: SIDE_ICONS[o.value] }));

/** The side of the store a visit opened, as its icon and words. */
export function SideMark({ side, className }: { side: string; className?: string }) {
  return (
    <IconWords icon={SIDE_ICONS[(side || "none") as keyof typeof SIDE_ICONS] ?? CircleHelp} className={className}>
      {sideLabel(side)}
    </IconWords>
  );
}

/** A page, with the side the visit opened under it: one table column, so the rest keep their room. */
export function PageCell({ page, side }: { page: string; side: string }) {
  return (
    <span className="grid gap-0.5">
      <span className="block truncate text-sm">{page || "/"}</span>
      <SideMark side={side} className="text-xs text-muted-foreground" />
    </span>
  );
}

/** A place as a pin and its words. */
export function PlaceMark({ place, className }: { place: string; className?: string }) {
  return (
    <IconWords icon={MapPin} className={className}>
      {place || "Not known"}
    </IconWords>
  );
}

/** Where the visit came from, with the campaign under it when there is one. */
export function SourceCell({ visit }: { visit: Visit }) {
  return (
    <span className="grid min-w-0">
      <SourceMark source={sourceLabel(visit.source)} className="font-medium text-foreground" />
      {visit.campaign ? <span className="truncate pl-5.5 text-xs text-muted-foreground">{visit.campaign}</span> : null}
    </span>
  );
}

/** A quiet mark for someone who has been here before. */
export function ReturningMark() {
  return (
    <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
      <Repeat2 aria-hidden strokeWidth={1.5} className="size-3.5" />
      Been here before
    </span>
  );
}

/** A visit as a phone card: where from, place and device, then the page and the length. */
export function VisitCard({ visit, heading, page }: { visit: Visit; heading?: React.ReactNode; page: string }) {
  return (
    <div className="grid gap-1.5">
      {heading}
      <SourceCell visit={visit} />
      <span className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-muted-foreground">
        <PlaceMark place={placeText(visit)} />
        <DeviceMark device={visit.device} />
        <SideMark side={visit.side} />
      </span>
      <span className="truncate text-sm text-foreground">{page || "/"}</span>
      <span className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
        <span>{pagesText(visit.pages)}</span>
        <span>{lengthText(visit.seconds)}</span>
        {visit.returning_visitor ? <ReturningMark /> : null}
      </span>
    </div>
  );
}
