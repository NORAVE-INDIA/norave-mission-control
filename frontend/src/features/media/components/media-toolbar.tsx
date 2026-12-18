"use client";

import { Images, Trash2 } from "lucide-react";

import { DebouncedSearch } from "@/components/shared/debounced-search";
import { PxSelect } from "@/components/shared/px-select";
import { Tabs, TabsList, TabsTab } from "@/components/ui/tabs";

import { SORTS, SORT_LABEL, type MediaFilters, type MediaSort, type MediaView } from "../lib/filters";

const SORT_ITEMS = SORTS.map((s) => ({ value: s, label: SORT_LABEL[s] }));

type Props = { filters: MediaFilters; onChange: (patch: Partial<MediaFilters>) => void };

/** Library or Trash, a search box that waits for a pause in typing, and the sort order. */
export function MediaToolbar({ filters, onChange }: Props) {
  return (
    <div className="mb-5 flex flex-col gap-3 sm:mb-6 lg:flex-row lg:items-end lg:justify-between">
      <Tabs value={filters.view} onValueChange={(v) => onChange({ view: v as MediaView })}>
        <TabsList aria-label="Library or trash">
          <TabsTab value="library" className="gap-1.5">
            <Images aria-hidden className="size-3.5" strokeWidth={1.5} />
            Library
          </TabsTab>
          <TabsTab value="trash" className="gap-1.5">
            <Trash2 aria-hidden className="size-3.5" strokeWidth={1.5} />
            Trash
          </TabsTab>
        </TabsList>
      </Tabs>
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
        <DebouncedSearch
          value={filters.q}
          onCommit={(q) => onChange({ q })}
          label="Search images by name or description"
          placeholder="Search by name or description"
          className="sm:w-72"
        />
        <PxSelect label="Sort images" value={filters.sort} items={SORT_ITEMS} onChange={(v) => onChange({ sort: v as MediaSort })} className="sm:w-44" contentClassName="min-w-44" />
      </div>
    </div>
  );
}
