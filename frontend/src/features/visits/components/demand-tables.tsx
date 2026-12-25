"use client";

import { useCallback, useMemo, useState } from "react";
import { LayoutGrid, Package, Ruler } from "lucide-react";

import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { Pagination, pageCount } from "@/components/shared/pagination";
import { Panel } from "@/components/shared/panel";
import { PillGroup } from "@/components/shared/pill-group";
import { useListParams } from "@/features/amazon/lib/use-list-params";

import type { DemandCollection, DemandOption, DemandProduct } from "../api/schemas";
import {
  countOf,
  countText,
  isThin,
  optionGrid,
  optionText,
  PANEL_PAGE,
  pageRows,
  rankProducts,
  rankText,
  rankUnit,
  RANK_BY,
  secondsText,
  sellStateLabel,
  stepsLine,
  type RankBy,
} from "../lib/demand";
import { Mosaic, MosaicSkeleton } from "./charts/mosaic";
import { Race } from "./charts/race";
import { SizeGrid, SizeGridSkeleton } from "./charts/size-grid";
import { NameCell, Num, ReviewsCell, starsText, ThinNote } from "./demand-parts";

type Props<T> = { rows: T[] | undefined; threshold: number };

const RANK_VIEWS = [
  { value: "mosaic", label: "Mosaic" },
  { value: "race", label: "Race" },
  { value: "table", label: "Table" },
] as const;
const OPTION_VIEWS = [
  { value: "grid", label: "Grid" },
  { value: "table", label: "Table" },
] as const;
const ONE_SIZE = [PANEL_PAGE] as const;
const PAD = "px-4 py-5 sm:px-5";

/** A panel's page, kept in the address under its own key so each ranked list pages on its own. */
export function usePanelPage(key: string, total: number) {
  const { params, go } = useListParams();
  const asked = Math.max(1, Math.floor(Number(params.get(key))) || 1);
  return { page: Math.min(asked, pageCount(total, PANEL_PAGE)), setPage: (p: number) => go({ [key]: p > 1 ? String(p) : "" }) };
}

/** Previous and next under a ranked list, only when it has more than one page. */
export function PanelPager({ page, total, onPage }: { page: number; total: number; onPage: (p: number) => void }) {
  if (total <= PANEL_PAGE) return null;
  return <Pagination page={page} size={PANEL_PAGE} total={total} sizes={ONE_SIZE} onPageChange={onPage} onSizeChange={() => {}} />;
}

/** The view switch in a panel's header. */
function ViewPills({ options, value, onChange }: { options: readonly { value: string; label: string }[]; value: string; onChange: (v: string) => void }) {
  return <PillGroup label="Show as" options={options} value={value} onChange={onChange} />;
}

/** A collection number, or "No pieces yet" when it has none (never a zero that reads as no demand). */
function PieceNum({ collection, value, thin }: { collection: DemandCollection; value: number; thin: boolean }) {
  return collection.pieces === 0 ? <span className="text-sm text-muted-foreground">No pieces yet</span> : <Num value={value} thin={thin} />;
}

const piecesText = (n: number) => `${n} ${n === 1 ? "piece" : "pieces"}`;
const visitsText = (n: number) => countText(Math.round(n));

export function CollectionsPanel({ rows, threshold }: Props<DemandCollection>) {
  const [view, setView] = useState("mosaic");
  const { page, setPage } = usePanelPage("cpage", rows?.length ?? 0);
  const shown = useMemo(() => (rows ? pageRows(rows, page) : undefined), [rows, page]);
  const first = (page - 1) * PANEL_PAGE + 1;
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
  const tiles = useMemo(
    () =>
      shown?.map((c) => ({
        key: c.id,
        label: c.name,
        image: c.thumb_url ?? null,
        value: countText(c.visits),
        unit: "opened",
        line: `${countText(c.product_visits)} went on to a piece · ${countOf(c.joins, "join", "joins")}`,
        empty: c.pieces === 0 ? "No pieces yet" : undefined,
      })),
    [shown],
  );
  const lanes = useMemo(
    () => shown?.map((c) => ({ key: c.id, label: c.name, note: piecesText(c.pieces), image: c.thumb_url ?? null, value: c.visits, thin: c.pieces > 0 && isThin(c.visits, threshold) })),
    [shown, threshold],
  );
  return (
    <Panel
      title="Collections ranked" icon={LayoutGrid}
      description="Visits that opened the collection, and how far they went."
      className="[&>div]:p-0" stackAction
      action={<ViewPills options={RANK_VIEWS} value={view} onChange={setView} />}
    >
      {!rows || !shown ? (
        view === "table" ? <EntityTableSkeleton columns={5} rows={4} /> : <MosaicSkeleton className={PAD} />
      ) : rows.length === 0 ? (
        <p className="px-4 py-6 text-sm text-muted-foreground sm:px-5">No collection is live yet.</p>
      ) : (
        <>
          {view === "mosaic" ? <Mosaic tiles={tiles} first={first} label="Collections ranked" className={PAD} /> : null}
          {view === "race" ? <Race rows={lanes} first={first} max={max} format={visitsText} label="Collections ranked" className={PAD} /> : null}
          {view === "table" ? (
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
          ) : null}
          {view !== "mosaic" ? <ThinNote rows={shown.filter((c) => c.pieces > 0)} threshold={threshold} /> : null}
          <PanelPager page={page} total={rows.length} onPage={setPage} />
        </>
      )}
    </Panel>
  );
}

export function ProductsPanel({ rows, threshold }: Props<DemandProduct>) {
  const [by, setBy] = useState<RankBy>("visits");
  const [view, setView] = useState("mosaic");
  const ranked = useMemo(() => rankProducts(rows ?? [], by), [rows, by]);
  const { page, setPage } = usePanelPage("ppage", ranked.length);
  const shown = useMemo(() => pageRows(ranked, page), [ranked, page]);
  const first = (page - 1) * PANEL_PAGE + 1;
  const max = useMemo(() => ranked.reduce((m, p) => Math.max(m, p[by]), 0), [ranked, by]);
  const format = useCallback((n: number) => rankText(by, n), [by]);
  const columns = useMemo<Column<DemandProduct>[]>(() => {
    const thin = (p: DemandProduct) => isThin(p.visits, threshold);
    return [
      { id: "name", header: "Product", cell: (p) => <NameCell name={p.name} thin={thin(p)} note={sellStateLabel(p.sell_state)} /> },
      { id: "visits", header: "Visits", cell: (p) => <Num value={p.visits} thin={thin(p)} /> },
      { id: "seconds", header: "Time on page", cell: (p) => <span className={`text-sm tabular-nums ${thin(p) ? "text-muted-foreground" : "text-foreground"}`}>{secondsText(p.seconds)}</span> },
      { id: "sizes", header: "Picked a size", cell: (p) => <Num value={p.sizes} thin={thin(p)} /> },
      { id: "wanted", header: "Wanted it", cell: (p) => <Num value={p.wanted} thin={thin(p)} /> },
      // Saves are counted as they stand now, whatever the range: a save is kept until it is let go.
      { id: "saved", header: "Saved now", cell: (p) => <Num value={p.saved} thin={thin(p)} /> },
      { id: "joins", header: "List joins", cell: (p) => <Num value={p.joins} thin={thin(p)} /> },
      // Reviews are counted as the store shows them now, whatever the range.
      { id: "reviews", header: "Reviews", cell: (p) => <ReviewsCell id={p.id} reviews={p.reviews} stars={p.stars} thin={thin(p)} /> },
      { id: "bag_adds", header: "Bag adds", cell: (p) => <Num value={p.bag_adds} thin={thin(p)} /> },
      { id: "reserved", header: "Reserved", cell: (p) => <Num value={p.reserved} thin={thin(p)} /> },
      { id: "paid", header: "Paid", cell: (p) => <Num value={p.paid} thin={thin(p)} /> },
    ];
  }, [threshold]);
  const tiles = useMemo(
    () => shown.map((p) => ({ key: p.id, label: p.name, image: p.thumb_url ?? null, value: rankText(by, p[by]), unit: rankUnit(by), line: stepsLine(p) })),
    [shown, by],
  );
  const lanes = useMemo(
    () => shown.map((p) => ({ key: p.id, label: p.name, note: sellStateLabel(p.sell_state), image: p.thumb_url ?? null, value: p[by], thin: isThin(p.visits, threshold) })),
    [shown, by, threshold],
  );
  return (
    <Panel
      title="Products ranked" icon={Package}
      description="Every live product, also those nobody opened."
      className="[&>div]:p-0"
      stackAction
      action={
        <div className="flex flex-wrap gap-x-4 gap-y-2 sm:justify-end">
          <ViewPills options={RANK_VIEWS} value={view} onChange={setView} />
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
        view === "table" ? <EntityTableSkeleton columns={5} rows={6} /> : <MosaicSkeleton className={PAD} />
      ) : ranked.length === 0 ? (
        <p className="px-4 py-6 text-sm text-muted-foreground sm:px-5">No product is live yet.</p>
      ) : (
        <>
          {view === "mosaic" ? <Mosaic tiles={tiles} first={first} label="Products ranked" className={PAD} /> : null}
          {view === "race" ? <Race rows={lanes} first={first} max={max} format={format} label="Products ranked" className={PAD} /> : null}
          {view === "table" ? (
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
                    <span>{countText(p.wanted)} wanted it</span>
                    <span>{countText(p.saved)} saved now</span>
                    <span>{countOf(p.joins, "join", "joins")}</span>
                    <span>{countOf(p.bag_adds, "bag add", "bag adds")}</span>
                    <span>{countOf(p.reserved, "reserved", "reserved")}</span>
                    <span>{countText(p.paid)} paid</span>
                    <span>
                      {countOf(p.reviews, "review", "reviews")}
                      {p.stars !== null ? `, ${starsText(p.stars)}` : ""}
                    </span>
                  </span>
                </div>
              )}
            />
          ) : null}
          {/* The race and the table grey the rows with too few visits; the mosaic does not. */}
          {view !== "mosaic" ? <ThinNote rows={shown} threshold={threshold} /> : null}
          <PanelPager page={page} total={ranked.length} onPage={setPage} />
        </>
      )}
    </Panel>
  );
}

export function OptionsPanel({ rows }: { rows: DemandOption[] | undefined }) {
  const [view, setView] = useState("grid");
  const grid = useMemo(() => optionGrid(rows ?? []), [rows]);
  // The grid pages by product, the table by option.
  const total = view === "grid" ? grid.rows.length : (rows?.length ?? 0);
  const { page, setPage } = usePanelPage("opage", total);
  const gridRows = useMemo(() => pageRows(grid.rows, page), [grid, page]);
  const shown = useMemo(() => (rows ? pageRows(rows, page) : undefined), [rows, page]);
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
      description="The sizes and colours people chose, darker where more people picked."
      className="[&>div]:p-0" stackAction
      action={
        <ViewPills
          options={OPTION_VIEWS} value={view}
          onChange={(v) => {
            setView(v);
            setPage(1);
          }}
        />
      }
    >
      {!rows || !shown ? (
        view === "table" ? <EntityTableSkeleton columns={3} rows={4} /> : <SizeGridSkeleton className={PAD} />
      ) : rows.length === 0 ? (
        <p className="px-4 py-6 text-sm text-muted-foreground sm:px-5">Nobody picked a size or colour in these days.</p>
      ) : (
        <>
          {view === "grid" ? (
            <SizeGrid grid={grid} rows={gridRows} label="Options picked" className="py-5 pl-4 sm:pl-5" />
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
          <PanelPager page={page} total={total} onPage={setPage} />
        </>
      )}
    </Panel>
  );
}
