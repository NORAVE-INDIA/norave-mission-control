"use client";

import { useEffect, useId, useState } from "react";

import { FormField } from "@/components/shared/form-field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

import { dateRangeBackwards, hasFilters, type AuditFilters } from "../lib/filters";
import { ACTION_OPTIONS } from "../lib/sentence";

const ANY = "any";
const ITEMS = [{ value: ANY, label: "Any action" }, ...ACTION_OPTIONS];

type Props = { filters: AuditFilters; onChange: (patch: Partial<AuditFilters>) => void; onClear: () => void };

/** Person, action and dates. The person box waits for a pause in typing before it searches. */
export function AuditFiltersBar({ filters, onChange, onClear }: Props) {
  const personId = useId();
  const actionId = useId();
  const fromId = useId();
  const toId = useId();
  // What is typed in the person box until the search runs. null means "show what the address says".
  const [draft, setDraft] = useState<string | null>(null);
  const [seen, setSeen] = useState(filters.actor);
  if (seen !== filters.actor) {
    // The address changed (search ran, back button, clear), so stop holding the typed text.
    setSeen(filters.actor);
    setDraft(null);
  }
  const person = draft ?? filters.actor;
  useEffect(() => {
    if (draft === null) return;
    const t = setTimeout(() => onChange({ actor: draft }), 400);
    return () => clearTimeout(t);
  }, [draft, onChange]);

  const backwards = dateRangeBackwards(filters);

  return (
    <div className="grid grid-cols-1 gap-3 border-b border-border p-4 sm:grid-cols-2 sm:p-5 lg:grid-cols-4">
      <FormField id={personId} label="Person">
        <Input id={personId} value={person} onChange={(e) => setDraft(e.target.value)} placeholder="Part of a name" autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
      <FormField id={actionId} label="What happened">
        <Select
          value={filters.action || ANY}
          items={ITEMS}
          onValueChange={(v) => {
            if (v) onChange({ action: v === ANY ? "" : v });
          }}
        >
          <SelectTrigger id={actionId} className="h-11 w-full text-base sm:h-9 sm:text-sm">
            <SelectValue />
          </SelectTrigger>
          <SelectContent alignItemWithTrigger={false} className="min-w-56">
            {ITEMS.map((i) => (
              <SelectItem key={i.value} value={i.value} className="min-h-10 sm:min-h-8">
                {i.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </FormField>
      <FormField id={fromId} label="From date" error={backwards ? "The end date must not be before the start date." : undefined}>
        <Input id={fromId} type="date" value={filters.from} max={filters.to || undefined} onChange={(e) => onChange({ from: e.target.value })} className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
      <FormField id={toId} label="To date">
        <Input id={toId} type="date" value={filters.to} min={filters.from || undefined} onChange={(e) => onChange({ to: e.target.value })} className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
      {hasFilters(filters) ? (
        <div className="sm:col-span-2 lg:col-span-4">
          <Button type="button" variant="ghost" className="h-11 px-3 sm:h-8" onClick={onClear}>
            Clear filters
          </Button>
        </div>
      ) : null}
    </div>
  );
}
