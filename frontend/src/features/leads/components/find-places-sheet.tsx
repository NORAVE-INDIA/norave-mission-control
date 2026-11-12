"use client";

import { Search } from "lucide-react";
import { useCallback, useId, useState } from "react";

import { DetailSheet } from "@/components/shared/detail-sheet";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { errorMessage } from "@/lib/api/client";

import { useSaveLeads, useSearchPlaces } from "../api/hooks";
import { LEAD_KINDS, type Place } from "../api/schemas";
import { PlaceRow, PlaceRowsSkeleton, placeKey } from "./place-rows";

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

  const toggle = useCallback((key: string) => setPicked((now) => (now.includes(key) ? now.filter((x) => x !== key) : [...now, key])), []);
  const run = (more: boolean) => {
    const q = more ? asked : query.trim();
    if (q.length < 3) return;
    search.mutate(
      { query: q, page_token: more ? next : undefined },
      {
        onSuccess: (r) => {
          setAsked(q);
          setNext(r.next_token);
          setPlaces((now) => (more ? [...now, ...r.places.filter((p) => !now.some((x) => placeKey(x) === placeKey(p)))] : r.places));
          if (!more) setPicked([]);
        },
      },
    );
  };
  const saveNow = () => {
    const chosen = places.filter((p) => picked.includes(placeKey(p)));
    save.mutate(
      { kind, places: chosen },
      {
        onSuccess: (r) => {
          setPlaces((now) => now.map((p) => (picked.includes(placeKey(p)) ? { ...p, saved_id: "saved" } : p)));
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
        <PlaceRowsSkeleton label="Searching" />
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
              <PlaceRow key={placeKey(p)} place={p} picked={picked.includes(placeKey(p))} onToggle={toggle} />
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
