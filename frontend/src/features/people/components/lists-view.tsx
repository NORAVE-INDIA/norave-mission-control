"use client";

import { MarkAllSeen, NewsElsewhere, RowDot } from "@/features/news/components/news-bits";
import { BellRing, CircleCheck, Download, Layers, ListChecks, Package, Phone, Ruler, type LucideIcon } from "lucide-react";
import { useEffect, useMemo, useState } from "react";

import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { IconBox } from "@/components/shared/icon-box";
import { StateMark } from "@/components/shared/state-mark";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { Pagination, pageCount } from "@/components/shared/pagination";
import { useListParams } from "@/features/amazon/lib/use-list-params";

import { useLists } from "../api/hooks";
import type { ListRow } from "../api/schemas";
import { kindLabel, listValue, phoneText, toldText, untoldText } from "../lib/people";
import { ListSheet } from "./list-sheet";

const KIND_ICONS: Record<ListRow["kind"], LucideIcon> = { product: Package, collection: Layers, variant: Ruler, batch: BellRing };

function Name({ list }: { list: ListRow }) {
  return (
    <span className="flex min-w-0 items-center gap-3">
      <IconBox icon={KIND_ICONS[list.kind]} />
      <span className="grid min-w-0">
        <span className="flex min-w-0 items-center gap-2">
          <span className="truncate font-medium text-foreground">{list.name}</span>
          <RowDot tab="/lists" row={listValue(list)} />
        </span>
        <span className="text-xs text-muted-foreground">{kindLabel(list.kind)}</span>
      </span>
    </span>
  );
}

/** Whether everyone on a list has been told: a bell to act on, a tick when done (E10c). */
function ToldMark({ list }: { list: ListRow }) {
  if (list.kind === "batch")
    return (
      <span className="inline-flex items-start gap-1.5 text-sm text-muted-foreground">
        <Download aria-hidden className="mt-0.5 size-4 shrink-0" strokeWidth={1.5} />
        Download it each time a batch opens
      </span>
    );
  if (list.by_phone > 0) return <StateMark icon={Phone} tone="bad">{phoneText(list.by_phone)}</StateMark>;
  return list.untold > 0 ? (
    <StateMark icon={BellRing} tone="look">{untoldText(list.untold)}</StateMark>
  ) : (
    <StateMark icon={CircleCheck} tone="good">{untoldText(list.untold)}</StateMark>
  );
}

function Told({ list }: { list: ListRow }) {
  return (
    <span className="grid gap-1">
      <ToldMark list={list} />
      {list.last_told_at ? <span className="text-xs text-muted-foreground">{toldText(list.last_told_at)}</span> : null}
    </span>
  );
}

const num = (n: number) => <span className="text-sm tabular-nums">{n.toLocaleString("en-IN")}</span>;

/** The Lists page: one row per product, collection or sold out size with people on it, and how many joined lately. */
export function ListsView() {
  const lists = useLists();
  const [open, setOpen] = useState<string | null>(null);
  const columns = useMemo<Column<ListRow>[]>(
    () => [
      { id: "name", header: "List", className: "max-w-[20rem]", cell: (l) => <Name list={l} /> },
      { id: "people", header: "People", cell: (l) => num(l.people) },
      { id: "agreed", header: "Agreed", cell: (l) => num(l.agreed) },
      { id: "today", header: "Today", cell: (l) => num(l.today) },
      { id: "week", header: "Last 7 days", cell: (l) => num(l.week) },
      { id: "told", header: "Told", cell: (l) => <Told list={l} /> },
    ],
    [],
  );
  const { page, size, go } = useListParams();
  const all = lists.data?.lists;
  const rows = all ?? [];
  // shortcut: pages in the browser, since there is one list per product or collection and People's filter needs them all.
  const shown = useMemo(() => (all ?? []).slice((page - 1) * size, page * size), [all, page, size]);
  const lastPage = pageCount(rows.length, size);
  useEffect(() => {
    if (all && page > lastPage) go({ page: lastPage > 1 ? String(lastPage) : "" });
  }, [all, page, lastPage, go]);
  const chosen = rows.find((l) => listValue(l) === open) ?? null;

  return (
    <>
      <PageHeader title="Lists" description="One list for every product or collection that is not open yet, one for every sold out size people wait for, and one for everyone who asked to hear of every new batch. Open one to see joins per day, download it or mark it as told." action={<MarkAllSeen tab="/lists" />} />
      {all ? <NewsElsewhere tab="/lists" shown={shown.map(listValue)} onOpen={setOpen} /> : null}
      {lists.isPending ? (
        <div className="border border-border">
          <EntityTableSkeleton columns={6} />
        </div>
      ) : lists.error ? (
        <LoadFailed icon={ListChecks} title="The lists did not load" error={lists.error} onRetry={() => void lists.refetch()} />
      ) : rows.length === 0 ? (
        <div className="border border-border">
          <EmptyState icon={ListChecks} title="No list has people yet" text="A list appears here when the first person joins it from a product that is not open yet or a size that is sold out." />
        </div>
      ) : (
        <div className="border border-border">
          <EntityTable
            label="Lists"
            columns={columns}
            rows={shown}
            rowKey={listValue}
            onRowClick={(l) => setOpen(listValue(l))}
            renderCard={(l) => (
              <button type="button" onClick={() => setOpen(listValue(l))} className="grid w-full gap-1 text-left">
                <Name list={l} />
                <span className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground tabular-nums">
                  <span>{l.people === 1 ? "1 person" : `${l.people} people`}</span>
                  <span>{l.today} today</span>
                  <span>{l.week} in 7 days</span>
                </span>
                <ToldMark list={l} />
              </button>
            )}
          />
          <Pagination page={page} size={size} total={rows.length} onPageChange={(n) => go({ page: String(n) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
        </div>
      )}
      <ListSheet list={chosen} onClose={() => setOpen(null)} />
    </>
  );
}
