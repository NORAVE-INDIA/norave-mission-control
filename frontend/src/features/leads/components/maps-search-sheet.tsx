"use client";

import { Map as MapIcon, Square } from "lucide-react";
import { useCallback, useId, useState } from "react";

import { DetailSheet } from "@/components/shared/detail-sheet";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { errorMessage } from "@/lib/api/client";

import { useSaveLeads, useScrapeJob, useStartScrape, useStopScrape } from "../api/hooks";
import { LEAD_KINDS, type Place } from "../api/schemas";
import { PlaceRow, PlaceRowsSkeleton, placeKey } from "./place-rows";

const DEPTHS = [
  { value: "1", label: "Quick, the first results" },
  { value: "2", label: "Normal" },
  { value: "4", label: "Deep, more results, slower" },
] as const;

/**
 * Search Google Maps from the Mac: one search a line, up to 5. The scraper runs in the background
 * (about a minute a search), then the places show here to tick and save as leads.
 */
export function MapsSearchSheet({ open, onOpenChange, onSaved }: { open: boolean; onOpenChange: (o: boolean) => void; onSaved: (text: string) => void }) {
  const ids = { q: useId(), depth: useId(), kind: useId() };
  const [text, setText] = useState("");
  const [depth, setDepth] = useState<string>("2");
  const [kind, setKind] = useState<string>("supplier");
  // Ticks and saves belong to one run: a new run (another start time) starts with none.
  const [sel, setSel] = useState<{ run: string; picked: string[]; saved: string[] }>({ run: "", picked: [], saved: [] });
  const job = useScrapeJob(open);
  const start = useStartScrape();
  const stop = useStopScrape();
  const save = useSaveLeads();
  const data = job.data;
  const running = data?.running === true;
  const run = data?.started_at ?? "";
  const picked = sel.run === run ? sel.picked : [];
  const savedKeys = sel.run === run ? sel.saved : [];

  const queries = text.split("\n").map((q) => q.trim()).filter(Boolean);
  const places: Place[] = (data?.places ?? []).map((p) => (savedKeys.includes(placeKey(p)) ? { ...p, saved_id: "saved" } : p));
  const toggle = useCallback(
    (key: string) =>
      setSel((s) => {
        const now = s.run === run ? s : { run, picked: [], saved: [] };
        return { ...now, picked: now.picked.includes(key) ? now.picked.filter((x) => x !== key) : [...now.picked, key] };
      }),
    [run],
  );
  const saveNow = () =>
    save.mutate(
      { kind, places: places.filter((p) => picked.includes(placeKey(p))) },
      {
        onSuccess: (r) => {
          setSel({ run, picked: [], saved: [...savedKeys, ...picked] });
          onSaved(r.skipped ? `${r.saved} saved, ${r.skipped} already in leads.` : `${r.saved} saved to leads.`);
        },
      },
    );

  return (
    <DetailSheet
      open={open}
      onOpenChange={onOpenChange}
      title="Search Google Maps"
      description="Runs on this Mac. Keep it to a few searches at a time."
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
          start.mutate({ queries, depth: Number(depth) });
        }}
      >
        <label htmlFor={ids.q} className="text-sm font-medium text-foreground">
          Searches, one a line (up to 5)
        </label>
        <Textarea id={ids.q} rows={4} value={text} onChange={(e) => setText(e.target.value)} disabled={running} placeholder={"leather belt manufacturer in a city\nwallet maker in a city"} />
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <label htmlFor={ids.depth} className="text-sm text-muted-foreground">
              How far to look
            </label>
            <PxSelect id={ids.depth} value={depth} items={DEPTHS} onChange={setDepth} disabled={running} />
          </div>
          <div className="grid gap-1.5">
            <label htmlFor={ids.kind} className="text-sm text-muted-foreground">
              Save as
            </label>
            <PxSelect id={ids.kind} value={kind} items={LEAD_KINDS} onChange={setKind} />
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          {running ? (
            <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={stop.isPending} onClick={() => stop.mutate()}>
              <Square aria-hidden strokeWidth={1.5} /> Stop
            </Button>
          ) : (
            <Button type="submit" className="h-11 px-4 sm:h-9" disabled={queries.length === 0 || queries.length > 5 || start.isPending}>
              <MapIcon aria-hidden strokeWidth={1.5} /> {start.isPending ? "Starting" : "Search"}
            </Button>
          )}
        </div>
        {start.error ? <p role="alert" className="text-sm text-danger">{errorMessage(start.error)}</p> : null}
        {queries.length > 5 ? <p className="text-sm text-danger">At most 5 searches a run.</p> : null}
      </form>
      <div aria-live="polite">
        {running ? (
          <>
            <p className="px-4 pt-3 text-sm text-foreground sm:px-5">
              Searching Google Maps for {data.queries.length} {data.queries.length === 1 ? "search" : "searches"}. About a minute each, you can leave this open.
            </p>
            <PlaceRowsSkeleton label="Searching Google Maps" />
          </>
        ) : data?.error ? (
          <p role="alert" className="p-5 text-sm text-danger">{data.error}</p>
        ) : data?.finished_at ? (
          places.length === 0 ? (
            <p className="p-5 text-sm text-muted-foreground">Nothing found for {data.queries.map((q) => `"${q}"`).join(", ")}. Try other words.</p>
          ) : (
            <>
              <p className="px-4 pt-3 text-xs text-muted-foreground sm:px-5">
                {places.length} found for {data.queries.map((q) => `"${q}"`).join(", ")}, {places.filter((p) => !p.saved_id).length} new.
              </p>
              <ul aria-label="Places found on Google Maps" className="mt-1">
                {places.map((p) => (
                  <PlaceRow key={placeKey(p)} place={p} picked={picked.includes(placeKey(p))} onToggle={toggle} />
                ))}
              </ul>
            </>
          )
        ) : (
          <p className="p-5 text-sm text-muted-foreground">Type what to look for and the city, for example leather belt manufacturer in the city you are visiting.</p>
        )}
      </div>
    </DetailSheet>
  );
}
