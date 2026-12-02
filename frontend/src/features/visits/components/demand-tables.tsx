"use client";

import { useMemo, useState } from "react";
import { LayoutGrid, Package, Ruler } from "lucide-react";

import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { Panel } from "@/components/shared/panel";
import { PillGroup } from "@/components/shared/pill-group";

import type { DemandCollection, DemandOption, DemandProduct } from "../api/schemas";
import { countOf, countText, isThin, optionText, rankProducts, RANK_BY, secondsText, sellStateLabel, type RankBy } from "../lib/demand";
import { NameCell, Num, ThinNote } from "./demand-parts";

type Props<T> = { rows: T[] | undefined; threshold: number };

/** A collection number, or "No pieces yet" when it has none (never a zero that reads as no demand). */
function PieceNum({ collection, value, thin }: { collection: DemandCollection; value: number; thin: boolean }) {
  return collection.pieces === 0 ? <span className="text-sm text-muted-foreground">No pieces yet</span> : <Num value={value} thin={thin} />;
}

export function CollectionsPanel({ rows, threshold }: Props<DemandCollection>) {
  const columns = useMemo<Column<DemandCollection>[]>(() => {
    const thin = (c: DemandCollection) => isThin(c.visits, threshold);
    const empty = (c: DemandCollection) => c.pieces === 0;
    return [
      { id: "name", header: "Collection", cell: (c) => <NameCell name={c.name} thin={!empty(c) && thin(c)} note={`${c.pieces} ${c.pieces === 1 ? "piece" : "pieces"}`} /> },
      { id: "visits", header: "Visits", cell: (c) => <PieceNum collection={c} value={c.visits} thin={thin(c)} /> },
      { id: "product_visits", header: "Went on to a piece", cell: (c) => <PieceNum collection={c} value={c.product_visits} thin={thin(c)} /> },
      { id: "seconds", header: "Time on page", cell: (c) => (empty(c) ? <span className="text-sm text-muted-foreground">No pieces yet</span> : <span className="text-sm tabular-nums text-foreground">{secondsText(c.seconds)}</span>) },
      { id: "joins", header: "List joins", cell: (c) => <PieceNum collection={c} value={c.joins} thin={thin(c)} /> },
    ];
  }, [threshold]);
  return (
    <Panel title="Collections ranked" icon={LayoutGrid} description="Visits that opened the collection, and those that went on to a piece in it." className="[&>div]:p-0">
      {!rows ? (
        <EntityTableSkeleton columns={5} rows={4} />
      ) : rows.length === 0 ? (
        <p className="px-4 py-6 text-sm text-muted-foreground sm:px-5">No collection is live yet.</p>
      ) : (
        <>
          <EntityTable
            label="Collections ranked"
            columns={columns}
            rows={rows}
            rowKey={(c) => c.id}
            renderCard={(c) => (
              <div className="grid gap-1.5">
                <NameCell name={c.name} thin={c.pieces > 0 && isThin(c.visits, threshold)} />
                {c.pieces === 0 ? (
                  <span className="text-sm text-muted-foreground">No pieces yet</span>
                ) : (
                  <span className="flex flex-wrap gap-x-4 gap-y-1 text-sm tabular-nums text-muted-foreground">
                    <span>{countOf(c.visits, "visit", "visits")}</span>
                    <span>{countText(c.product_visits)} went on to a piece</span>
                    <span>{secondsText(c.seconds)} on page</span>
                    <span>{countOf(c.joins, "join", "joins")}</span>
                  </span>
                )}
              </div>
            )}
          />
          <ThinNote rows={rows.filter((c) => c.pieces > 0)} threshold={threshold} />
        </>
      )}
    </Panel>
  );
}

export function ProductsPanel({ rows, threshold }: Props<DemandProduct>) {
  const [by, setBy] = useState<RankBy>("visits");
  const ranked = useMemo(() => rankProducts(rows ?? [], by), [rows, by]);
  const columns = useMemo<Column<DemandProduct>[]>(() => {
    const thin = (p: DemandProduct) => isThin(p.visits, threshold);
    return [
      { id: "name", header: "Product", cell: (p) => <NameCell name={p.name} thin={thin(p)} note={sellStateLabel(p.sell_state)} /> },
      { id: "visits", header: "Visits", cell: (p) => <Num value={p.visits} thin={thin(p)} /> },
      { id: "seconds", header: "Time on page", cell: (p) => <span className={`text-sm tabular-nums ${thin(p) ? "text-muted-foreground" : "text-foreground"}`}>{secondsText(p.seconds)}</span> },
      { id: "sizes", header: "Picked a size", cell: (p) => <Num value={p.sizes} thin={thin(p)} /> },
      { id: "joins", header: "List joins", cell: (p) => <Num value={p.joins} thin={thin(p)} /> },
      { id: "bag_adds", header: "Bag adds", cell: (p) => <Num value={p.bag_adds} thin={thin(p)} /> },
      { id: "reserved", header: "Reserved", cell: (p) => <Num value={p.reserved} thin={thin(p)} /> },
      { id: "paid", header: "Paid", cell: (p) => <Num value={p.paid} thin={thin(p)} /> },
    ];
  }, [threshold]);
  return (
    <Panel
      title="Products ranked" icon={Package}
      description="Every live product, also those nobody opened."
      className="[&>div]:p-0"
      stackAction
      action={<PillGroup label="Rank by" options={RANK_BY} value={by} onChange={(v) => setBy(v as RankBy)} className="sm:justify-end" />}
    >
      {!rows ? (
        <EntityTableSkeleton columns={5} rows={6} />
      ) : ranked.length === 0 ? (
        <p className="px-4 py-6 text-sm text-muted-foreground sm:px-5">No product is live yet.</p>
      ) : (
        <>
          <EntityTable
            label="Products ranked"
            columns={columns}
            rows={ranked}
            rowKey={(p) => p.id}
            renderCard={(p) => (
              <div className="grid gap-1.5">
                <NameCell name={p.name} thin={isThin(p.visits, threshold)} note={sellStateLabel(p.sell_state)} />
                <span className="flex flex-wrap gap-x-4 gap-y-1 text-sm tabular-nums text-muted-foreground">
                  <span>{countOf(p.visits, "visit", "visits")}</span>
                  <span>{secondsText(p.seconds)} on page</span>
                  <span>{countText(p.sizes)} picked a size</span>
                  <span>{countOf(p.joins, "join", "joins")}</span>
                  <span>{countOf(p.bag_adds, "bag add", "bag adds")}</span>
                  <span>{countOf(p.reserved, "reserved", "reserved")}</span>
                  <span>{countText(p.paid)} paid</span>
                </span>
              </div>
            )}
          />
          <ThinNote rows={ranked} threshold={threshold} />
        </>
      )}
    </Panel>
  );
}

export function OptionsPanel({ rows }: { rows: DemandOption[] | undefined }) {
  const columns = useMemo<Column<DemandOption>[]>(
    () => [
      { id: "name", header: "Product", cell: (o) => <span className="font-medium text-foreground">{o.name}</span> },
      { id: "option", header: "Option", cell: (o) => <span className="text-sm text-foreground">{optionText(o.kind, o.value)}</span> },
      { id: "visits", header: "Visits", cell: (o) => <span className="text-sm tabular-nums text-foreground">{countText(o.visits)}</span> },
    ],
    [],
  );
  return (
    <Panel title="Options picked" icon={Ruler} description="The sizes and colours people chose, most picked first." className="[&>div]:p-0">
      {!rows ? (
        <EntityTableSkeleton columns={3} rows={4} />
      ) : rows.length === 0 ? (
        <p className="px-4 py-6 text-sm text-muted-foreground sm:px-5">Nobody picked a size or colour in these days.</p>
      ) : (
        <EntityTable
          label="Options picked"
          columns={columns}
          rows={rows}
          rowKey={(o) => `${o.slug}:${o.kind}:${o.value}`}
          renderCard={(o) => (
            <div className="grid gap-1">
              <span className="font-medium text-foreground">{o.name}</span>
              <span className="text-sm tabular-nums text-muted-foreground">
                {optionText(o.kind, o.value)}, {countOf(o.visits, "visit", "visits")}
              </span>
            </div>
          )}
        />
      )}
    </Panel>
  );
}
