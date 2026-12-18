import { Camera, CircleHelp, Globe, Keyboard, MapPin, MessageCircle, Monitor, Repeat2, Search, Smartphone, Sparkles, Tablet, ThumbsUp, type LucideIcon } from "lucide-react";
import { createElement } from "react";

import { cn } from "@/lib/utils";

import type { Visit } from "../api/schemas";
import { deviceLabel, lengthText, pagesText, placeText, sourceLabel } from "../lib/visits";

// Keyed by the source's code or its words, as the server sends either (E10c). No brand logos in the icon set, so a
// plain object stands for each place.
const SOURCE_ICONS: Record<string, LucideIcon> = {
  instagram: Camera,
  whatsapp: MessageCircle,
  google: Search,
  facebook: ThumbsUp,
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

/** A small icon and its words, the one look for a source, a place or a device in a row. */
export function IconWords({ icon, children, className }: { icon: LucideIcon; children: React.ReactNode; className?: string }) {
  return (
    <span className={cn("inline-flex min-w-0 items-center gap-1.5", className)}>
      {createElement(icon, { "aria-hidden": true, className: "size-4 shrink-0 text-muted-foreground", strokeWidth: 1.5 })}
      <span className="min-w-0 truncate">{children}</span>
    </span>
  );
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
