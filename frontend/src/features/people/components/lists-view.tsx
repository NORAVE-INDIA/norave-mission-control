"use client";

import { ListChecks } from "lucide-react";
import { useMemo, useState } from "react";

import { EmptyState } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { errorMessage } from "@/lib/api/client";

import { useLists } from "../api/hooks";
import type { ListRow } from "../api/schemas";
import { kindLabel, listValue, toldText, untoldText } from "../lib/people";
import { ListSheet } from "./list-sheet";

function Name({ list }: { list: ListRow }) {
  return (
    <span className="grid min-w-0">
      <span className="truncate font-medium text-foreground">{list.name}</span>
      <span className="text-xs text-muted-foreground">{kindLabel(list.kind)}</span>
    </span>
  );
}

function Told({ list }: { list: ListRow }) {
  return (
    <span className="grid">
      <span className="text-sm">{untoldText(list.untold)}</span>
      <span className="text-xs text-muted-foreground">{toldText(list.last_told_at)}</span>
    </span>
  );
}

const num = (n: number) => <span className="text-sm tabular-nums">{n.toLocaleString("en-IN")}</span>;

/** The Lists page: one row per product or collection with people on it, and how many joined lately. */
export function ListsView() {
  const lists = useLists();
  const [open, setOpen] = useState<string | null>(null);
  const columns = useMemo<Column<ListRow>[]>(
    () => [
      { id: "name", header: "List", className: "max-w-[16rem]", cell: (l) => <Name list={l} /> },
      { id: "people", header: "People", cell: (l) => num(l.people) },
      { id: "agreed", header: "Agreed", cell: (l) => num(l.agreed) },
      { id: "today", header: "Today", cell: (l) => num(l.today) },
      { id: "week", header: "Last 7 days", cell: (l) => num(l.week) },
      { id: "told", header: "Told", cell: (l) => <Told list={l} /> },
    ],
    [],
  );
  const rows = lists.data?.lists ?? [];
  const chosen = rows.find((l) => listValue(l) === open) ?? null;

  return (
    <>
      <PageHeader title="Lists" description="One list for every product or collection that is not open yet. Open one to see joins per day, download it or mark it as told." />
      {lists.isPending ? (
        <div className="border border-border">
          <EntityTableSkeleton columns={6} />
        </div>
      ) : lists.error ? (
        <p role="alert" className="text-sm text-danger">{errorMessage(lists.error)}</p>
      ) : rows.length === 0 ? (
        <div className="border border-border">
          <EmptyState icon={ListChecks} title="No list has people yet" text="A list appears here when the first person joins it from a product that is not open yet." />
        </div>
      ) : (
        <div className="border border-border">
          <EntityTable
            label="Lists"
            columns={columns}
            rows={rows}
            rowKey={listValue}
            onRowClick={(l) => setOpen(listValue(l))}
            renderCard={(l) => (
              <button type="button" onClick={() => setOpen(listValue(l))} className="grid w-full gap-1 text-left">
                <Name list={l} />
                <span className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground tabular-nums">
                  <span>{l.people} people</span>
                  <span>{l.today} today</span>
                  <span>{l.week} in 7 days</span>
                </span>
                <span className="text-xs text-muted-foreground">{untoldText(l.untold)}</span>
              </button>
            )}
          />
        </div>
      )}
      <ListSheet list={chosen} onClose={() => setOpen(null)} />
    </>
  );
}
