"use client";

import { UserRound } from "lucide-react";
import { useEffect, useMemo, useState } from "react";

import { DebouncedSearch } from "@/components/shared/debounced-search";
import { EmptyState } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { Pagination } from "@/components/shared/pagination";
import { PxSelect } from "@/components/shared/px-select";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { errorMessage } from "@/lib/api/client";
import { formatClock, formatDateIst } from "@/lib/format";

import { useLists, usePeople } from "../api/hooks";
import type { Person } from "../api/schemas";
import { DAY_CHOICES, listValue, peopleQuery, whoText } from "../lib/people";
import { PersonSheet } from "./person-sheet";

function Contact({ person }: { person: Person }) {
  return (
    <span className="grid min-w-0">
      <span className="font-medium whitespace-nowrap text-foreground tabular-nums">{whoText(person)}</span>
      {person.phone && person.email ? <span className="truncate text-xs text-muted-foreground">{person.email}</span> : null}
    </span>
  );
}

function Lists({ person }: { person: Person }) {
  if (person.lists.length === 0) return <span className="text-sm text-muted-foreground">None</span>;
  const [first, ...rest] = person.lists;
  return (
    <span className="grid min-w-0">
      <span className="truncate text-sm">{first.name}</span>
      {rest.length > 0 ? <span className="text-xs text-muted-foreground">and {rest.length} more</span> : null}
    </span>
  );
}

function Joined({ person }: { person: Person }) {
  const d = new Date(person.joined_at);
  return (
    <span className="grid">
      <span className="text-sm whitespace-nowrap tabular-nums">{formatClock(d)}</span>
      <span className="text-xs whitespace-nowrap text-muted-foreground">{formatDateIst(d)}</span>
    </span>
  );
}

const COLUMNS = 6;

/** The People page: everyone who joined a list, searched by number or email, filtered by list and days. */
export function PeopleView() {
  const { params, page, size, go } = useListParams();
  const q = params.get("q") ?? "";
  const listParam = params.get("list") ?? "";
  const days = params.get("days") ?? "";
  const lists = useLists();
  const people = usePeople(peopleQuery({ q, list: listParam, days, page, size }));
  // A person can be opened from the address (the link in a visit), then from a click.
  const [clicked, setOpen] = useState<string | null>(null);
  const open = clicked ?? params.get("open");

  const listItems = useMemo(() => [{ value: "", label: "All lists" }, ...(lists.data?.lists ?? []).map((l) => ({ value: listValue(l), label: l.name }))], [lists.data]);
  const columns = useMemo<Column<Person>[]>(
    () => [
      { id: "who", header: "Contact", cell: (p) => <Contact person={p} /> },
      { id: "agreed", header: "Agreed", cell: (p) => <span className="text-sm">{p.contact_ok ? "Yes" : "No"}</span> },
      { id: "lists", header: "Lists", className: "max-w-[14rem]", cell: (p) => <Lists person={p} /> },
      { id: "source", header: "First came from", cell: (p) => <span className="text-sm">{p.source || "Not known"}</span> },
      { id: "city", header: "Place", cell: (p) => <span className="text-sm">{p.city || "Not known"}</span> },
      { id: "joined", header: "Joined", cell: (p) => <Joined person={p} /> },
    ],
    [],
  );
  const filtered = Boolean(q || listParam || days);
  // Past the last page (the only person on it was removed, or an old bookmark): go to the last page instead of saying nobody is here.
  const total = people.data?.total ?? 0;
  const pastEnd = Boolean(people.data) && !people.isPlaceholderData && people.data?.people.length === 0 && total > 0 && page > 1;
  const lastPage = Math.max(1, Math.ceil(total / size));
  useEffect(() => {
    if (pastEnd) go({ page: lastPage > 1 ? String(lastPage) : "" });
  }, [pastEnd, lastPage, go]);

  return (
    <>
      <PageHeader title="People" description="Everyone who left their details to hear when something opens. Open a person to see their lists and visits." />
      <div className="mb-4 flex flex-wrap items-end gap-3">
        <DebouncedSearch label="Search by mobile number or email" placeholder="Mobile number or email" value={q} onCommit={(v) => go({ q: v, page: "" })} className="w-full sm:w-72" />
        <div className="grid gap-1.5">
          <span className="tracking-label text-[0.65rem] uppercase text-muted-foreground">List</span>
          <PxSelect label="Choose a list" value={listParam} items={listItems} onChange={(v) => go({ list: v, page: "" })} className="h-11 min-w-48 sm:h-9" />
        </div>
        <div className="grid gap-1.5">
          <span className="tracking-label text-[0.65rem] uppercase text-muted-foreground">Days</span>
          <PxSelect label="Days they joined" value={days} items={DAY_CHOICES} onChange={(v) => go({ days: v, page: "" })} className="h-11 min-w-40 sm:h-9" />
        </div>
      </div>
      {people.isPending || pastEnd ? (
        <div className="border border-border">
          <EntityTableSkeleton columns={COLUMNS} />
        </div>
      ) : people.error ? (
        <p role="alert" className="text-sm text-danger">{errorMessage(people.error)}</p>
      ) : people.data.people.length === 0 ? (
        <div className="border border-border">
          <EmptyState icon={UserRound} title={filtered ? "Nobody matches" : "Nobody has joined a list yet"} text={filtered ? "Try another number, list or days." : "People appear here as soon as someone leaves their details on a product that is not open yet."} />
        </div>
      ) : (
        <div className="border border-border">
          <EntityTable
            label="People"
            columns={columns}
            rows={people.data.people}
            rowKey={(p) => p.id}
            onRowClick={(p) => setOpen(p.id)}
            renderCard={(p) => (
              <button type="button" onClick={() => setOpen(p.id)} className="grid w-full gap-1 text-left">
                <Contact person={p} />
                <Lists person={p} />
                <span className="text-xs text-muted-foreground">
                  {[p.source || "Not known", p.contact_ok ? "Agreed to be contacted" : "Has not agreed", formatDateIst(new Date(p.joined_at))].join(", ")}
                </span>
              </button>
            )}
          />
          <Pagination page={page} size={size} total={people.data.total} onPageChange={(n) => go({ page: String(n) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
        </div>
      )}
      <PersonSheet id={open} onClose={() => { setOpen(null); if (params.get("open")) go({ open: "" }); }} />
    </>
  );
}
