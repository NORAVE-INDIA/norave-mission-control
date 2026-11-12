"use client";

import { DebouncedSearch } from "@/components/shared/debounced-search";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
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
          <TabsTab value="library">Library</TabsTab>
          <TabsTab value="trash">Trash</TabsTab>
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
        <Select
          value={filters.sort}
          items={SORT_ITEMS}
          onValueChange={(v) => {
            if (v) onChange({ sort: v as MediaSort });
          }}
        >
          <SelectTrigger aria-label="Sort images" className="h-11 w-full text-base sm:h-9 sm:w-44 sm:text-sm">
            <SelectValue />
          </SelectTrigger>
          <SelectContent alignItemWithTrigger={false} className="min-w-44">
            {SORT_ITEMS.map((i) => (
              <SelectItem key={i.value} value={i.value} className="min-h-10 sm:min-h-8">
                {i.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
    </div>
  );
}
