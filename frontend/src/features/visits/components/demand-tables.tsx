"use client";

import { useMemo, useState } from "react";
import { LayoutGrid, Package, Ruler } from "lucide-react";

import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { Pagination, pageCount } from "@/components/shared/pagination";
import { Panel } from "@/components/shared/panel";
import { PillGroup } from "@/components/shared/pill-group";
import { useListParams } from "@/features/amazon/lib/use-list-params";

import type { DemandCollection, DemandOption, DemandProduct } from "../api/schemas";
import {
  COLLECTION_STEPS,
  countOf,
  countText,
  isThin,
  optionText,
  PANEL_PAGE,
  pageRows,
  PRODUCT_STEPS,
  productSteps,
  rankDisplay,
  rankProducts,
  RANK_BY,
  secondsText,
  sellStateLabel,
  type RankBy,
} from "../lib/demand";
import { RankBars } from "./charts/rank-bars";
import { StepBars } from "./charts/step-bars";
import { NameCell, Num, ThinNote } from "./demand-parts";

type Props<T> = { rows: T[] | undefined; threshold: number };

const VIEWS = [
  { value: "chart", label: "Chart" },
  { value: "table", label: "Table" },
] as const;
const ONE_SIZE = [PANEL_PAGE] as const;
const PAD = "px-4 py-5 sm:px-5";

/** A panel's page, kept in the address under its own key so each ranked list pages on its own. */
function usePanelPage(key: string, total: number) {
  const { params, go } = useListParams();
  const asked = Math.max(1, Math.floor(Number(params.get(key))) || 1);
  return { page: Math.min(asked, pageCount(total, PANEL_PAGE)), setPage: (p: number) => go({ [key]: p > 1 ? String(p) : "" }) };
}

/** Previous and next under a ranked list, only when it has more than one page. */
function PanelPager({ page, total, onPage }: { page: number; total: number; onPage: (p: number) => void }) {
  if (total <= PANEL_PAGE) return null;
  return <Pagination page={page} size={PANEL_PAGE} total={total} sizes={ONE_SIZE} onPageChange={onPage} onSizeChange={() => {}} />;
}

/** The chart or table switch in a panel's header. */
function ViewPills({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  return <PillGroup label="Show as" options={VIEWS} value={value} onChange={onChange} />;
}

/** A collection number, or "No pieces yet" when it has none (never a zero that reads as no demand). */
function PieceNum({ collection, value, thin }: { collection: DemandCollection; value: number; thin: boolean }) {
  return collection.pieces === 0 ? <span className="text-sm text-muted-foreground">No pieces yet</span> : <Num value={value} thin={thin} />;
}

const piecesText = (n: number) => `${n} ${n === 1 ? "piece" : "pieces"}`;

export function CollectionsPanel({ rows, threshold }: Props<DemandCollection>) {
  const [view, setView] = useState("chart");
  const { page, setPage } = usePanelPage("cpage", rows?.length ?? 0);
  const shown = useMemo(() => (rows ? pageRows(rows, page) : undefined), [rows, page]);
  const max = useMemo(() => (rows ?? []).reduce((m, c) => Math.max(m, c.visits), 0), [rows]);
  const columns = useMemo<Column<DemandCollection>[]>(() => {
    const thin = (c: DemandCollection) => isThin(c.visits, threshold);
    const empty = (c: DemandCollection) => c.pieces === 0;
    return [
      { id: "name", header: "Collection", cell: (c) => <NameCell name={c.name} thin={!empty(c) && thin(c)} note={piecesText(c.pieces)} /> },
      { id: "visits", header: "Visits", cell: (c) => <PieceNum collection={c} value={c.visits} thin={thin(c)} /> },
      { id: "product_visits", header: "Went on to a piece", cell: (c) => <PieceNum collection={c} value={c.product_visits} thin={thin(c)} /> },
      { id: "seconds", header: "Time on page", cell: (c) => (empty(c) ? <span className="text-sm text-muted-foreground">No pieces yet</span> : <span className="text-sm tabular-nums text-foreground">{secondsText(c.seconds)}</span>) },
      { id: "joins", header: "List joins", cell: (c) => <PieceNum collection={c} value={c.joins} thin={thin(c)} /> },
    ];
  }, [threshold]);
  const bars = useMemo(
    () =>
      shown?.map((c) => ({
        key: c.id,
        label: c.name,
        note: piecesText(c.pieces),
        values: [c.visits, c.product_visits, c.joins],
        thin: c.pieces > 0 && isThin(c.visits, threshold),
        empty: c.pieces === 0 ? "No pieces yet" : undefined,
      })),
    [shown, threshold],
  );
  return (
    <Panel
      title="Collections ranked" icon={LayoutGrid}
      description="Visits that opened the collection, and how far they went."
      className="[&>div]:p-0" stackAction
      action={<ViewPills value={view} onChange={setView} />}
    >
      {!rows || !shown ? (
        view === "chart" ? <StepBars rows={undefined} steps={COLLECTION_STEPS} max={0} label="Collections ranked" empty="" className={PAD} /> : <EntityTableSkeleton columns={5} rows={4} />
      ) : rows.length === 0 ? (
        <p className="px-4 py-6 text-sm text-muted-foreground sm:px-5">No collection is live yet.</p>
      ) : (
        <>
          {view === "chart" ? (
            <StepBars rows={bars} steps={COLLECTION_STEPS} max={max} label="Collections ranked" empty="" className={PAD} />
          ) : (
            <EntityTable
              label="Collections ranked"
              columns={columns}
              rows={shown}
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
          )}
          <ThinNote rows={shown.filter((c) => c.pieces > 0)} threshold={threshold} />
          <PanelPager page={page} total={rows.length} onPage={setPage} />
        </>
      )}
    </Panel>
  );
}

export function ProductsPanel({ rows, threshold }: Props<DemandProduct>) {
  const [by, setBy] = useState<RankBy>("visits");
  const [view, setView] = useState("chart");
  const ranked = useMemo(() => rankProducts(rows ?? [], by), [rows, by]);
  const { page, setPage } = usePanelPage("ppage", ranked.length);
  const shown = useMemo(() => pageRows(ranked, page), [ranked, page]);
  const max = useMemo(() => ranked.reduce((m, p) => Math.max(m, p.visits), 0), [ranked]);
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
  const bars = useMemo(
    () =>
      shown.map((p) => ({
        key: p.id,
        label: p.name,
        note: sellStateLabel(p.sell_state),
        values: productSteps(p),
        display: rankDisplay(p, by),
        thin: isThin(p.visits, threshold),
      })),
    [shown, by, threshold],
  );
  return (
    <Panel
      title="Products ranked" icon={Package}
      description="Every live product, also those nobody opened, and how far people went."
      className="[&>div]:p-0"
      stackAction
      action={
        <div className="flex flex-wrap gap-x-4 gap-y-2 sm:justify-end">
          <ViewPills value={view} onChange={setView} />
          <PillGroup
            label="Rank by" options={RANK_BY} value={by}
            onChange={(v) => {
              setBy(v as RankBy);
              setPage(1);
            }}
          />
        </div>
      }
    >
      {!rows ? (
        view === "chart" ? <StepBars rows={undefined} steps={PRODUCT_STEPS} max={0} label="Products ranked" empty="" className={PAD} /> : <EntityTableSkeleton columns={5} rows={6} />
      ) : ranked.length === 0 ? (
        <p className="px-4 py-6 text-sm text-muted-foreground sm:px-5">No product is live yet.</p>
      ) : (
        <>
          {view === "chart" ? (
            <StepBars rows={bars} steps={PRODUCT_STEPS} max={max} label="Products ranked" empty="" className={PAD} />
          ) : (
            <EntityTable
              label="Products ranked"
              columns={columns}
              rows={shown}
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
          )}
          <ThinNote rows={shown} threshold={threshold} />
          <PanelPager page={page} total={ranked.length} onPage={setPage} />
        </>
      )}
    </Panel>
  );
}

export function OptionsPanel({ rows }: { rows: DemandOption[] | undefined }) {
  const [view, setView] = useState("chart");
  const { page, setPage } = usePanelPage("opage", rows?.length ?? 0);
  const shown = useMemo(() => (rows ? pageRows(rows, page) : undefined), [rows, page]);
  const max = useMemo(() => (rows ?? []).reduce((m, o) => Math.max(m, o.visits), 0), [rows]);
  const bars = useMemo(() => shown?.map((o) => ({ key: `${o.slug}:${o.kind}:${o.value}`, label: o.name, note: optionText(o.kind, o.value), value: o.visits })), [shown]);
  const columns = useMemo<Column<DemandOption>[]>(
    () => [
      { id: "name", header: "Product", cell: (o) => <span className="font-medium text-foreground">{o.name}</span> },
      { id: "option", header: "Option", cell: (o) => <span className="text-sm text-foreground">{optionText(o.kind, o.value)}</span> },
      { id: "visits", header: "Visits", cell: (o) => <span className="text-sm tabular-nums text-foreground">{countText(o.visits)}</span> },
    ],
    [],
  );
  return (
    <Panel
      title="Options picked" icon={Ruler}
      description="The sizes and colours people chose, most picked first."
      className="[&>div]:p-0" stackAction
      action={<ViewPills value={view} onChange={setView} />}
    >
      {!rows || !shown ? (
        view === "chart" ? <RankBars rows={undefined} label="Options picked" empty="" className={PAD} /> : <EntityTableSkeleton columns={3} rows={4} />
      ) : rows.length === 0 ? (
        <p className="px-4 py-6 text-sm text-muted-foreground sm:px-5">Nobody picked a size or colour in these days.</p>
      ) : (
        <>
          {view === "chart" ? (
            <RankBars rows={bars} max={max} label="Options picked" empty="Nobody picked a size or colour in these days." className={PAD} />
          ) : (
            <EntityTable
              label="Options picked"
              columns={columns}
              rows={shown}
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
          <PanelPager page={page} total={rows.length} onPage={setPage} />
        </>
      )}
    </Panel>
  );
}
