"use client";

import { Search, Star } from "lucide-react";
import { memo, useCallback, useId, useState } from "react";

import { DetailSheet } from "@/components/shared/detail-sheet";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useSaveLeads, useSearchPlaces } from "../api/hooks";
import { LEAD_KINDS, type Place } from "../api/schemas";
import { ratingText } from "../lib/contact";

type RowProps = { place: Place; picked: boolean; onToggle: (id: string) => void };

const Row = memo(function Row({ place, picked, onToggle }: RowProps) {
  const saved = Boolean(place.saved_id);
  const id = `place-${place.place_id}`;
  const rating = ratingText(place.rating, place.reviews);
  return (
    <li className="flex min-h-14 items-start gap-3 border-b border-border px-4 py-3 last:border-b-0 sm:px-5">
      <Checkbox id={id} className="mt-1" checked={picked || saved} disabled={saved} onCheckedChange={() => onToggle(place.place_id)} />
      <label htmlFor={id} className={cn("grid min-w-0 flex-1 cursor-pointer gap-0.5", saved && "cursor-not-allowed opacity-60")}>
        <span className="text-sm font-medium text-foreground">{place.name}</span>
        <span className="text-xs text-muted-foreground">{[place.category, place.city].filter(Boolean).join(", ") || "No category"}</span>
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

function ResultsSkeleton() {
  return (
    <div aria-busy aria-label="Searching" className="divide-y divide-border">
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

/**
 * Search Google Places ("leather belt makers in a city"), tick the useful ones and save them as leads.
 * Up to 20 a page, "Show more" for the next page, 60 a search at most (Google's limit).
 */
export function FindPlacesSheet({ open, onOpenChange, onSaved }: { open: boolean; onOpenChange: (o: boolean) => void; onSaved: (text: string) => void }) {
  const queryId = useId();
  const kindId = useId();
  const [query, setQuery] = useState("");
  const [asked, setAsked] = useState("");
  const [kind, setKind] = useState<string>("supplier");
  const [places, setPlaces] = useState<Place[]>([]);
  const [next, setNext] = useState("");
  const [picked, setPicked] = useState<string[]>([]);
  const search = useSearchPlaces();
  const save = useSaveLeads();

  const toggle = useCallback((id: string) => setPicked((now) => (now.includes(id) ? now.filter((x) => x !== id) : [...now, id])), []);
  const run = (more: boolean) => {
    const q = more ? asked : query.trim();
    if (q.length < 3) return;
    search.mutate(
      { query: q, page_token: more ? next : undefined },
      {
        onSuccess: (r) => {
          setAsked(q);
          setNext(r.next_token);
          setPlaces((now) => (more ? [...now, ...r.places.filter((p) => !now.some((x) => x.place_id === p.place_id))] : r.places));
          if (!more) setPicked([]);
        },
      },
    );
  };
  const saveNow = () => {
    const chosen = places.filter((p) => picked.includes(p.place_id));
    save.mutate(
      { kind, places: chosen },
      {
        onSuccess: (r) => {
          setPlaces((now) => now.map((p) => (picked.includes(p.place_id) ? { ...p, saved_id: "saved" } : p)));
          setPicked([]);
          onSaved(r.skipped ? `${r.saved} saved, ${r.skipped} already in leads.` : `${r.saved} saved to leads.`);
        },
      },
    );
  };

  const fresh = places.filter((p) => !p.saved_id).length;
  return (
    <DetailSheet
      open={open}
      onOpenChange={onOpenChange}
      title="Find places"
      description="Search Google for shops and makers, then save the ones worth a call."
      footer={
        <>
          <p role="status" aria-live="polite" className="mr-auto text-xs text-muted-foreground tabular-nums">
            {save.error ? <span className="text-danger">{errorMessage(save.error)}</span> : `${picked.length} picked`}
          </p>
          <Button type="button" className="h-11 px-4 sm:h-9" disabled={picked.length === 0 || save.isPending} onClick={saveNow}>
            {save.isPending ? "Saving" : picked.length > 1 ? `Save ${picked.length} leads` : "Save lead"}
          </Button>
        </>
      }
    >
      <form
        className="grid gap-3 border-b border-border p-4 sm:px-5"
        onSubmit={(e) => {
          e.preventDefault();
          run(false);
        }}
      >
        <label htmlFor={queryId} className="text-sm font-medium text-foreground">
          What and where
        </label>
        <div className="flex gap-2">
          <Input id={queryId} value={query} onChange={(e) => setQuery(e.target.value)} placeholder="leather belt makers in a city" className="h-11 min-w-0 flex-1 sm:h-9" maxLength={200} />
          <Button type="submit" className="h-11 shrink-0 px-3 sm:h-9" disabled={query.trim().length < 3 || search.isPending}>
            <Search aria-hidden strokeWidth={1.5} />
            Search
          </Button>
        </div>
        <div className="grid gap-1.5">
          <label htmlFor={kindId} className="text-sm text-muted-foreground">
            Save as
          </label>
          <PxSelect id={kindId} value={kind} items={LEAD_KINDS} onChange={setKind} className="sm:max-w-60" />
        </div>
      </form>
      {search.isPending && places.length === 0 ? (
        <ResultsSkeleton />
      ) : search.error ? (
        <p role="alert" className="p-5 text-sm text-danger">
          {errorMessage(search.error)}
        </p>
      ) : places.length === 0 ? (
        <p className="p-5 text-sm text-muted-foreground">{asked ? "Google found nothing for that. Try other words." : "Results show here. Each search uses one Google request."}</p>
      ) : (
        <>
          <p className="px-4 pt-3 text-xs text-muted-foreground sm:px-5">
            {places.length} found for &ldquo;{asked}&rdquo;, {fresh} new.
          </p>
          <ul aria-label="Places found" className="mt-1">
            {places.map((p) => (
              <Row key={p.place_id} place={p} picked={picked.includes(p.place_id)} onToggle={toggle} />
            ))}
          </ul>
          {next ? (
            <div className="p-4 sm:px-5">
              <Button type="button" variant="outline" className="h-11 w-full sm:h-9" disabled={search.isPending} onClick={() => run(true)}>
                {search.isPending ? "Loading" : "Show more"}
              </Button>
            </div>
          ) : null}
        </>
      )}
    </DetailSheet>
  );
}
