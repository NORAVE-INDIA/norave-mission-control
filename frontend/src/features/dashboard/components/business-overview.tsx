"use client";

import { Coins, IndianRupee, Package, RotateCcw, ShoppingBag, TrendingUp, TriangleAlert } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";

import { Area, AreaChart } from "@/components/charts/area-chart";
import { BarList } from "@/components/charts/bar-list";
import { Grid } from "@/components/charts/grid";
import { ChartTooltip } from "@/components/charts/tooltip";
import { XAxis } from "@/components/charts/x-axis";
import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { Skeleton } from "@/components/ui/skeleton";
import { PillGroup } from "@/components/shared/pill-group";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useSession } from "@/features/auth/components/session-provider";
import { percent } from "@/features/finance/lib/margin";
import { useOrdersToday } from "@/features/orders/api/hooks";
import { REFUNDS_LIST } from "@/features/orders/lib/orders";
import { countText } from "@/features/visits/lib/demand";
import { dayDate, dayLabel } from "@/features/visits/lib/charts";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { type Overview, useOverview } from "../api/overview";

const RANGES = [
  { value: "today", label: "Today" },
  { value: "7", label: "7 days" },
  { value: "30", label: "30 days" },
  { value: "month", label: "This month" },
  { value: "last_month", label: "Last month" },
] as const;
type RangeKey = (typeof RANGES)[number]["value"];

const iso = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;

/** The days a dashboard range covers, today included. */
export function overviewDays(key: RangeKey, now: Date): { from: string; to: string } {
  const y = now.getFullYear();
  const m = now.getMonth();
  if (key === "today") return { from: iso(now), to: iso(now) };
  if (key === "month") return { from: iso(new Date(y, m, 1)), to: iso(now) };
  if (key === "last_month") return { from: iso(new Date(y, m - 1, 1)), to: iso(new Date(y, m, 0)) };
  return { from: iso(new Date(y, m, now.getDate() - Number(key) + 1)), to: iso(now) };
}

// A rupee amount in lakhs is wider than half the Sales card, or a third of it below 1280, so money tiles take the full row until then.
const WIDE = "col-span-2 grid grid-cols-1 xl:col-span-1";

/** The Sales card's numbers: the counts for everyone who sees orders, and for money roles what shoppers paid, what was
 * invoiced and what was left after the pieces, each saying how it is counted. */
function Tiles({ o }: { o: Overview }) {
  const m = o.money;
  const paid = o.orders?.paid_paise ?? null;
  return (
    <div className="grid grid-cols-2 gap-3 sm:gap-4 xl:grid-cols-3">
      {o.orders ? (
        <>
          <KpiTile href="/orders" label="Paid orders" icon={ShoppingBag} value={countText(o.orders.paid)} hint="Paid in these days" />
          <KpiTile href="/orders" label="Pieces sold" icon={Package} value={countText(o.orders.pieces)} hint="In those orders" />
        </>
      ) : null}
      {paid !== null ? (
        <div className={WIDE}>
          <KpiTile href="/payouts" label="Paid by shoppers" icon={IndianRupee} value={formatPaise(paid)} hint="At checkout, before refunds, real orders only" />
        </div>
      ) : null}
      {m ? (
        <>
          <div className={WIDE}>
            <KpiTile href="/profit" label="Invoiced sales" icon={Coins} value={m.lines > 0 ? formatPaise(m.sales_paise) : null} emptyText="Nothing invoiced" hint="Before GST, counted when packed" />
          </div>
          <div className={WIDE}>
            <KpiTile
              href="/margin"
              label="After the pieces"
              icon={TrendingUp}
              value={m.lines > 0 ? formatPaise(m.cm1_paise) : null}
              emptyText="Nothing invoiced"
              hint={m.lines > 0 ? `${percent(m.cm1_paise, m.sales_paise)} of invoiced sales${m.unknown_cost > 0 ? `, ${m.unknown_cost} without a cost` : ""}` : undefined}
            />
          </div>
        </>
      ) : null}
    </div>
  );
}

/** The Sales card's last line, edge to edge under the card's padding. */
const FOOT = "-mx-4 -mb-4 flex min-h-11 items-center gap-3 px-4 py-2 text-sm sm:-mx-5 sm:-mb-5 sm:px-5";

/** Refunds stay on their own clock, the last 7 days, as the list they open counts them. */
function Refunds() {
  const { can } = useSession();
  const today = useOrdersToday(can("orders.view"));
  const d = today.data;
  if (today.isPending) {
    return (
      <div role="status" aria-label="Loading refunds" className={cn(FOOT, "border-t border-border")}>
        <Skeleton className="size-4" />
        <Skeleton className="h-3 w-48" />
      </div>
    );
  }
  const text = !d ? "Could not load" : d.refunds === 0 ? "None" : d.refunds_paise === null ? countText(d.refunds) : `${countText(d.refunds)}, ${formatPaise(d.refunds_paise)}`;
  return (
    <Link
      href={`/orders?status=${REFUNDS_LIST}`}
      className={cn(FOOT, "border-t border-border transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring")}
    >
      <RotateCcw aria-hidden className="size-4 shrink-0 text-muted-foreground" strokeWidth={1.5} />
      <span className="text-foreground">Refunds in the last 7 days</span>
      <span className={d ? "text-muted-foreground" : "text-danger"}>{` · ${text}`}</span>
    </Link>
  );
}

function SalesChart({ m }: { m: NonNullable<Overview["money"]> }) {
  const days = useMemo(() => m.days.filter((d) => d.sales_paise !== 0 || d.cm1_paise !== 0), [m.days]);
  const data = useMemo(() => days.map((d) => ({ date: dayDate(d.day), sales: d.sales_paise / 100, cm1: d.cm1_paise / 100 })), [days]);
  const labels = useMemo(() => days.map((d) => dayLabel(d.day)), [days]);
  if (days.length < 2) return <p className="text-sm text-muted-foreground">A chart shows once sales are invoiced on two days or more.</p>;
  return (
    <figure aria-label="Sales and margin after the pieces, by day" className="m-0 grid gap-2">
      <div className="h-48 sm:h-60">
        <AreaChart data={data} aspectRatio="auto" className="h-full" margin={{ left: 20, right: 20, top: 16, bottom: 28 }}>
          <Grid horizontal />
          <Area dataKey="sales" fill="var(--chart-1)" stroke="var(--chart-1)" fillOpacity={0.18} strokeWidth={1.5} />
          <Area dataKey="cm1" fill="var(--chart-2)" stroke="var(--chart-2)" fillOpacity={0} strokeWidth={1.5} />
          <XAxis numTicks={Math.min(days.length, 5)} labels={labels} />
          <ChartTooltip
            showDatePill={false}
            rows={(p) => [
              { color: "var(--chart-1)", label: "Invoiced sales", value: formatPaise(Math.round(Number(p.sales ?? 0) * 100)) },
              { color: "var(--chart-2)", label: "After the pieces", value: formatPaise(Math.round(Number(p.cm1 ?? 0) * 100)) },
            ]}
          />
        </AreaChart>
      </div>
      <figcaption className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
        <span className="inline-flex items-center gap-1.5">
          <span aria-hidden className="h-0.5 w-3 bg-chart-1" />
          Invoiced sales
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span aria-hidden className="h-0.5 w-3 bg-chart-2" />
          After the pieces
        </span>
      </figcaption>
    </figure>
  );
}

function Section({ title, children, className }: { title: string; children: React.ReactNode; className?: string }) {
  return (
    <section className={cn("grid content-start gap-3 border border-border p-4 sm:p-5", className)}>
      <h3 className="text-[0.65rem] tracking-label text-muted-foreground uppercase">{title}</h3>
      {children}
    </section>
  );
}

function OverviewSkeleton({ tiles }: { tiles: number }) {
  return (
    <div role="status" aria-busy aria-label="Loading sales" className="grid grid-cols-2 gap-3 sm:gap-4 xl:grid-cols-3">
      {Array.from({ length: tiles }, (_, i) => (
        <div key={i} className={i >= 2 ? WIDE : undefined}>
          <KpiTileSkeleton />
        </div>
      ))}
    </div>
  );
}

/**
 * These days (D3): one set of range pills drives every number under it. The Sales card first (paid orders and pieces;
 * for money roles what shoppers paid, invoiced sales and what was left after the pieces, then those by day), then what
 * sold and where orders went. Each part only for the roles that may see it: the server leaves the rest out.
 */
export function BusinessOverview() {
  const router = useRouter();
  const { can } = useSession();
  const { params, go } = useListParams();
  const raw = params.get("range");
  const range: RangeKey = RANGES.some((r) => r.value === raw) ? (raw as RangeKey) : "month";
  const [now] = useState(() => new Date());
  const { from, to } = overviewDays(range, now);
  const overview = useOverview(from, to);
  const o = overview.data;
  if (o && !o.orders && !o.money) return null;
  return (
    <section aria-labelledby="these-days" className="mb-6 grid gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 id="these-days" className="font-display text-lg text-foreground">
          These days
        </h2>
        <PillGroup label="Days" options={RANGES} value={range} onChange={(v) => go({ range: v === "month" ? "" : v })} />
      </div>
      <Section title="Sales">
        {overview.isPending ? (
          <OverviewSkeleton tiles={(can("orders.view") ? 2 : 0) + (can("orders.view") && can("money.view") ? 1 : 0) + (can("money.view") && can("costs.view") ? 2 : 0)} />
        ) : overview.isError && !o ? (
          <p role="alert" className="flex items-center gap-2 text-sm text-danger">
            <TriangleAlert aria-hidden className="size-4" strokeWidth={1.5} />
            Sales could not load just now. The rest of the page still works.
          </p>
        ) : o ? (
          <div className={cn("grid gap-4", (overview.isFetching || overview.isPlaceholderData) && "opacity-80")}>
            {/* Offline the new range waits (paused, not failed), so the last range's numbers would sit under the new pill. */}
            {overview.isPlaceholderData && !overview.isFetching ? (
              <p role="status" className="flex items-start gap-2 text-sm text-muted-foreground">
                <TriangleAlert aria-hidden className="mt-0.5 size-4 shrink-0" strokeWidth={1.5} />
                These days could not load yet, so the numbers below are from the days before. They update once the connection is back.
              </p>
            ) : null}
            <Tiles o={o} />
            {o.money ? <SalesChart m={o.money} /> : null}
            {!o.money && o.orders?.paid_paise == null ? <p className="text-sm text-muted-foreground">Only owners, admins and finance see money.</p> : null}
          </div>
        ) : null}
        {can("orders.view") ? <Refunds /> : null}
      </Section>
      {o && ((o.money && o.money.products.length > 0) || (o.orders && o.orders.states.length > 0)) ? (
        <div className={cn("grid items-start gap-4 lg:grid-cols-2", (overview.isFetching || overview.isPlaceholderData) && "opacity-80")}>
          {o.money && o.money.products.length > 0 ? (
            <Section title="What sold">
              <BarList
                label="Invoiced sales by product"
                className="md:grid-cols-1"
                items={o.money.products.map((p) => ({ key: p.id, label: p.name, value: p.sales_paise, valueText: formatPaise(p.sales_paise) }))}
                onSelect={(id) => router.push(`/margin?range=365&by=sizes&product=${id}`)}
              />
            </Section>
          ) : null}
          {o.orders && o.orders.states.length > 0 ? (
            <Section title="Where orders went">
              <BarList
                label="Paid orders by state"
                className="md:grid-cols-1"
                items={o.orders.states.map((s) => ({ key: s.code || "none", label: s.name, value: s.orders, valueText: countText(s.orders) }))}
                onSelect={() => router.push("/orders")}
              />
            </Section>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
