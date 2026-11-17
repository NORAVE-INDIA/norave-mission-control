"use client";

import { Star } from "lucide-react";
import { memo } from "react";

import { Checkbox } from "@/components/ui/checkbox";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

import type { Place } from "../api/schemas";
import { ratingText } from "../lib/contact";
import { LeadAddress } from "./lead-address";

/** The key of a place in a result list: Google's id, or the name and phone when there is none. */
export function placeKey(p: Place): string {
  return p.place_id || `${p.name}|${p.phone}`;
}

type RowProps = { place: Place; picked: boolean; onToggle: (key: string) => void };

/** One place found, with a tick box. A place already in leads shows ticked and cannot be picked again. */
export const PlaceRow = memo(function PlaceRow({ place, picked, onToggle }: RowProps) {
  const saved = Boolean(place.saved_id);
  const key = placeKey(place);
  const id = `place-${key.replace(/[^\w-]/g, "")}`;
  const rating = ratingText(place.rating, place.reviews);
  return (
    <li className="flex min-h-14 items-start gap-3 border-b border-border px-4 py-3 last:border-b-0 sm:px-5">
      <Checkbox id={id} className="mt-1" checked={picked || saved} disabled={saved} onCheckedChange={() => onToggle(key)} />
      <label htmlFor={id} className={cn("grid min-w-0 flex-1 cursor-pointer gap-0.5", saved && "cursor-not-allowed opacity-60")}>
        <span className="text-sm font-medium text-foreground">{place.name}</span>
        {place.category ? <span className="text-xs text-muted-foreground">{place.category}</span> : null}
        <LeadAddress address={place.address} city={place.city} className="text-xs text-muted-foreground" />
        <span className="flex flex-wrap gap-x-3 text-xs text-muted-foreground">
          {place.phone ? <span>{place.phone}</span> : <span>No phone listed</span>}
          {rating ? (
            <span className="inline-flex items-center gap-1">
              <Star aria-hidden className="size-3" strokeWidth={1.5} />
              {rating}
            </span>
          ) : null}
          {saved ? <span className="text-foreground">Already in leads</span> : null}
        </span>
      </label>
    </li>
  );
});

/** Loading rows with the shape of a result list. */
export function PlaceRowsSkeleton({ label }: { label: string }) {
  return (
    <div aria-busy aria-label={label} className="divide-y divide-border">
      {Array.from({ length: 6 }, (_, i) => (
        <div key={i} className="flex gap-3 px-5 py-3">
          <Skeleton className="size-4" />
          <div className="grid flex-1 gap-1.5">
            <Skeleton className={cn("h-4", skeletonWidth(i))} />
            <Skeleton className={cn("h-3", skeletonWidth(i + 2))} />
          </div>
        </div>
      ))}
    </div>
  );
}
