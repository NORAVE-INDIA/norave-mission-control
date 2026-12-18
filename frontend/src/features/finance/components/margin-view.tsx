"use client";

import { ArrowRight, Banknote, Boxes, Calculator, CircleHelp, Coins, Hourglass, Layers, Package, ReceiptText, Ruler, TrendingUp, X } from "lucide-react";
import Link from "next/link";
import { memo, useMemo, useState } from "react";

import { Area, AreaChart } from "@/components/charts/area-chart";
import { Grid } from "@/components/charts/grid";
import { ChartTooltip } from "@/components/charts/tooltip";
import { XAxis } from "@/components/charts/x-axis";
import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { PageHeader } from "@/components/shared/page-header";
import { Pagination } from "@/components/shared/pagination";
import { Panel } from "@/components/shared/panel";
import { PillGroup } from "@/components/shared/pill-group";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { dayDate, dayLabel } from "@/features/visits/lib/charts";
import { useIsMobile } from "@/hooks/use-mobile";
import { formatDay } from "@/lib/format";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { type Group, type Margin, useMargin } from "../api/margin";
import { RANGES, RANGE_WORDS, type RangeKey, netSales, percent, rangeDays } from "../lib/margin";

type View = "orders" | "sizes" | "batches";
const VIEWS = [
  { value: "orders", label: "Orders", icon: ReceiptText },
  { value: "sizes", label: "Sizes", icon: Ruler },
  { value: "batches", label: "Batches", icon: Layers },
] as const;
const SIZES = [10, 20, 50] as const;

/** The page while it loads, in its shape: four tiles, the chart, the list. */
export function MarginSkeleton() {
  return (
    <div role="status" aria-busy aria-label="Loading margins" className="grid gap-4">
      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <KpiTileSkeleton key={i} />
        ))}
      </div>
      <Skeleton className="h-56 w-full sm:h-72" />
      {[0, 1, 2, 3, 4].map((i) => (
        <Skeleton key={i} className={cn("h-10", skeletonWidth(i))} />
      ))}
    </div>
  );
}

/** Sales and what was left after the pieces, a day at a time. */
function DaysChart({ days }: { days: Group[] }) {
  const mobile = useIsMobile();
  const data = useMemo(() => days.map((d) => ({ date: dayDate(d.key), sales: netSales(d) / 100, cm1: d.cm1_paise / 100 })), [days]);
  const labels = useMemo(() => days.map((d) => dayLabel(d.key)), [days]);
  if (days.length < 2) return null;
  return (
    <figure aria-label="Sales and margin after the pieces, by day" className="m-0 grid gap-2">
      <div className="h-56 sm:h-72">
        <AreaChart data={data} aspectRatio="auto" className="h-full" margin={{ left: 20, right: 20, top: 16, bottom: 28 }}>
          <Grid horizontal />
          <Area dataKey="sales" fill="var(--chart-1)" stroke="var(--chart-1)" fillOpacity={0.18} strokeWidth={1.5} />
          <Area dataKey="cm1" fill="var(--chart-2)" stroke="var(--chart-2)" fillOpacity={0} strokeWidth={1.5} />
          <XAxis numTicks={Math.min(days.length, mobile ? 4 : 7)} labels={labels} />
          <ChartTooltip
            showDatePill={false}
            rows={(p) => [
              { color: "var(--chart-1)", label: "Sales before GST", value: formatPaise(Math.round(Number(p.sales ?? 0) * 100)) },
              { color: "var(--chart-2)", label: "After the pieces", value: formatPaise(Math.round(Number(p.cm1 ?? 0) * 100)) },
            ]}
          />
        </AreaChart>
      </div>
      <figcaption className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
        <span className="inline-flex items-center gap-1.5">
          <span aria-hidden className="h-0.5 w-3 bg-chart-1" />
          Sales before GST
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span aria-hidden className="h-0.5 w-3 bg-chart-2" />
          After the pieces
        </span>
      </figcaption>
    </figure>
  );
}

/** A row's figure; one still waiting on a cost or a fee shows an hourglass in grey, so gaps stand apart from money (E10d). */
function Figure({ label, value, bad, wait }: { label: string; value: string; bad?: boolean; wait?: boolean }) {
  return (
    <p className={cn("flex justify-between gap-3 text-xs tabular-nums sm:block sm:text-sm", bad ? "text-danger" : wait ? "text-muted-foreground" : "text-foreground")}>
      <span className="text-muted-foreground sm:sr-only">{label}</span>
      <span className="inline-flex items-center gap-1.5">
        {wait ? <Hourglass aria-hidden className="size-3.5 shrink-0" strokeWidth={1.5} /> : null}
        {value}
      </span>
    </p>
  );
}

/** One order, size or batch: what it sold and kept. */
const GroupRow = memo(function GroupRow({ g }: { g: Group }) {
  const net = netSales(g);
  const known = g.lines > 0;
  const fee = known && g.fee_unknown < g.lines;
  return (
    <li className="grid gap-1 border-b border-border py-3 last:border-b-0 sm:grid-cols-[minmax(0,1.6fr)_repeat(3,minmax(0,1fr))] sm:items-baseline sm:gap-4">
      <div className="min-w-0">
        {g.link ? (
          <Link href={g.link} className="inline-flex min-h-11 items-center text-sm text-foreground underline-offset-4 hover:underline sm:min-h-0">
            {g.label}
          </Link>
        ) : (
          <span className="text-sm text-foreground">{g.label}</span>
        )}
        <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
          {known ? null : <CircleHelp aria-hidden className="size-3.5 shrink-0" strokeWidth={1.5} />}
          {known ? `${g.pieces} ${g.pieces === 1 ? "piece" : "pieces"}` : "No piece cost yet"}
          {g.unknown_cost > 0 && known ? `, ${g.unknown_cost} without a cost` : ""}
        </p>
      </div>
      <Figure label="Sales before GST" value={known ? formatPaise(net) : "None counted"} wait={!known} />
      <Figure label="After the pieces" value={known ? `${formatPaise(g.cm1_paise)}, ${percent(g.cm1_paise, net)}` : "Not known"} bad={known && g.cm1_paise < 0} wait={!known} />
      <Figure
        label="After fees and refunds"
        value={!known ? "Not known" : fee ? `${formatPaise(g.cm2_paise)}, ${percent(g.cm2_paise, g.cm2_sales_paise)}` : "Fee not known yet"}
        bad={fee && g.cm2_paise < 0}
        wait={!fee}
      />
    </li>
  );
});

/** The groups of one view, a page at a time. */
function GroupList({ list, empty }: { list: Group[]; empty: string }) {
  const [wanted, setPage] = useState(1);
  const [size, setSize] = useState<(typeof SIZES)[number]>(10);
  const page = Math.min(wanted, Math.max(1, Math.ceil(list.length / size)));
  if (list.length === 0) return <p className="py-6 text-center text-sm text-muted-foreground">{empty}</p>;
  return (
    <div className="grid gap-2">
      <div aria-hidden className="hidden grid-cols-[minmax(0,1.6fr)_repeat(3,minmax(0,1fr))] gap-4 text-[0.62rem] tracking-label text-muted-foreground uppercase sm:grid">
        <span>Weakest first</span>
        <span>Sales before GST</span>
        <span>After the pieces</span>
        <span>After fees and refunds</span>
      </div>
      <ul>
        {list.slice((page - 1) * size, page * size).map((g) => (
          <GroupRow key={g.key} g={g} />
        ))}
      </ul>
      {list.length > SIZES[0] ? <Pagination page={page} size={size} total={list.length} sizes={SIZES} onPageChange={setPage} onSizeChange={(n) => { setSize(n); setPage(1); }} /> : null}
    </div>
  );
}

function Tiles({ m }: { m: Margin }) {
  const t = m.totals;
  const net = netSales(t);
  const counted = t.lines > 0;
  const fee = counted && t.fee_unknown < t.lines;
  return (
    <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
      <KpiTile label="Sales before GST" icon={Coins} value={counted ? formatPaise(net) : null} emptyText="None counted" hint={counted ? `${t.pieces} ${t.pieces === 1 ? "piece" : "pieces"} invoiced` : undefined} />
      <KpiTile label="After the pieces" icon={Package} value={counted ? formatPaise(t.cm1_paise) : null} emptyText="Not known" hint={counted ? `${percent(t.cm1_paise, net)} of sales` : undefined} />
      <KpiTile
        label="After fees and refunds"
        icon={TrendingUp}
        value={fee ? formatPaise(t.cm2_paise) : null}
        emptyText="Fee not known yet"
        hint={t.fee_unknown > 0 ? t.fee_unknown === 1 ? "1 line waits for its fee" : `${t.fee_unknown} lines wait for their fee` : fee ? `${percent(t.cm2_paise, t.cm2_sales_paise)} of sales` : undefined}
      />
      <KpiTile label="No piece cost yet" icon={CircleHelp} value={String(t.unknown_cost)} hint={t.unknown_cost > 0 ? "Left out above. Set their cost below." : "Every line has a cost."} href={m.unknown.length > 0 ? "#no-cost" : undefined} />
    </div>
  );
}

/** Lines whose piece cost is not known: never counted as free, each a tap from setting its cost. */
function Unknown({ m }: { m: Margin }) {
  if (m.unknown.length === 0) return null;
  return (
    <Panel id="no-cost" className="scroll-mt-20" title="No piece cost yet" icon={CircleHelp} description="These are left out of the numbers above until their cost is set.">
      <ul>
        {m.unknown.slice(0, 50).map((l, i) => (
          <li key={`${l.invoice_id}:${i}`} className="flex flex-col gap-1 border-b border-border py-3 last:border-b-0 sm:flex-row sm:items-center sm:justify-between">
            <div className="min-w-0">
              <p className="text-sm text-foreground">{l.description}</p>
              <p className="text-xs text-muted-foreground">
                {l.order_number || l.invoice}, {formatDay(l.day)}, {formatPaise(l.sale_paise)}
              </p>
            </div>
            {l.product_id ? (
              <Link href={`/products/${l.product_id}#costs`} className="inline-flex min-h-11 items-center gap-1.5 text-xs text-foreground underline-offset-4 hover:underline sm:min-h-9">
                Set its cost
                <ArrowRight aria-hidden className="size-3.5" strokeWidth={1.5} />
              </Link>
            ) : null}
          </li>
        ))}
      </ul>
      {m.unknown.length > 50 ? <p className="pt-2 text-xs text-muted-foreground">And {m.unknown.length - 50} more.</p> : null}
    </Panel>
  );
}

/**
 * Margin (Phase 13b): what each order, size and batch earned once the piece's cost (after the pieces), then Razorpay's
 * fee and refunds (after fees and refunds), are taken off. Sales count when invoiced, at packing. Money and costs roles.
 */
export function MarginView() {
  const { params, go } = useListParams();
  const raw = params.get("range");
  const range: RangeKey = RANGES.some((r) => r === raw) ? (raw as RangeKey) : "month";
  const view: View = VIEWS.some((v) => v.value === params.get("by")) ? (params.get("by") as View) : "orders";
  const [now] = useState(() => new Date());
  const { from, to } = rangeDays(range, now);
  const only = { order: params.get("order") ?? "", product: params.get("product") ?? "", batch: params.get("batch") ?? "" };
  const narrowed = only.order !== "" || only.product !== "" || only.batch !== "";
  const margin = useMargin(from, to, only);
  const m = margin.data;

  return (
    <>
      <PageHeader
        title="Margin"
        description="What each sale earned once the piece's cost, then Razorpay's fee and refunds, are taken off. Sales count when invoiced, at packing."
        action={
          <div className="flex flex-wrap items-center gap-2">
            <PillGroup label="Days" options={RANGES.map((r) => ({ value: r, label: RANGE_WORDS[r] }))} value={range} onChange={(v) => go({ range: v === "month" ? "" : v })} />
            {/* After the pieces, fees and running costs: the month's profit (13c). */}
            <Link href="/profit" className={cn(buttonVariants({ variant: "outline" }), "h-11 gap-2 px-3 sm:h-8")}>
              <Calculator aria-hidden className="size-4" strokeWidth={1.5} />
              Profit and loss
            </Link>
          </div>
        }
      />
      {narrowed ? (
        <div className="mb-4 flex flex-wrap items-center gap-2 text-sm">
          <span className="text-muted-foreground">Only</span>
          <span className="text-foreground">{m?.only.label || (only.order ? "this order" : only.product ? "this product" : "this batch")}</span>
          <Button variant="outline" className="h-11 gap-1.5 px-3 sm:h-8" onClick={() => go({ order: "", product: "", batch: "" })}>
            <X aria-hidden className="size-3.5" strokeWidth={1.5} />
            Show everything
          </Button>
        </div>
      ) : null}
      {margin.isPending ? (
        <MarginSkeleton />
      ) : margin.isError && !m ? (
        <div className="border border-border">
          <LoadFailed icon={TrendingUp} title="The margin did not load" error={margin.error} onRetry={() => void margin.refetch()} />
        </div>
      ) : m && m.totals.lines + m.totals.unknown_cost === 0 ? (
        <div className="border border-border">
          <EmptyState icon={Boxes} title="Nothing invoiced in these days" text="Orders count here once they are packed and their invoice is issued." action={range !== "365" ? <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => go({ range: "365" })}>Show 12 months</Button> : undefined} />
        </div>
      ) : m ? (
        <div className={cn("grid gap-6", margin.isFetching && "opacity-80")}>
          {margin.isError ? <p role="status" className="text-xs text-muted-foreground">Could not check again just now, so this is the last answer.</p> : null}
          <Tiles m={m} />
          {m.totals.fee_unknown > 0 ? (
            <Link href="/payouts" className="-mt-3 inline-flex min-h-11 w-fit items-center gap-1.5 text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-8">
              <Banknote aria-hidden className="size-3.5" strokeWidth={1.5} />
              Fees come in with Razorpay&apos;s payouts, usually within a few days
            </Link>
          ) : null}
          <DaysChart days={m.days.filter((d) => d.lines > 0)} />
          <Panel title="Where the margin comes from" icon={TrendingUp} description="Each order, size or batch, the weakest first. Tap one to open it.">
            <div className="grid gap-4">
              <ChoiceToggle label="Show by" options={VIEWS} value={view} onChange={(v) => go({ by: v === "orders" ? "" : v })} className="grid-cols-3 sm:w-fit" />
              {view === "orders" ? <GroupList key="orders" list={m.orders} empty="No orders in these days." /> : null}
              {view === "sizes" ? <GroupList key="sizes" list={m.sizes} empty="No sizes in these days." /> : null}
              {view === "batches" ? <GroupList key="batches" list={m.batches} empty="No pre-order batch was invoiced in these days." /> : null}
            </div>
          </Panel>
          <Unknown m={m} />
          <p className="text-xs text-muted-foreground">
            A piece costs what its batch&apos;s purchase order paid, freight and packing in; else the last order sent before the sale, else its purchase cost that day. Razorpay&apos;s fee counts before its GST, which is claimed back. Credit notes come off sales; a piece that came back costs nothing, a lost parcel keeps its cost. Amazon&apos;s fees and shipping are not counted yet.
          </p>
        </div>
      ) : null}
    </>
  );
}
