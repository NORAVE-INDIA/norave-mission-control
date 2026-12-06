"use client";

import { AlarmClock, Coins, Package, PackageOpen, ShoppingBag, TrendingUp, TriangleAlert } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";

import { Area, AreaChart } from "@/components/charts/area-chart";
import { BarList } from "@/components/charts/bar-list";
import { Grid } from "@/components/charts/grid";
import { ChartTooltip } from "@/components/charts/tooltip";
import { XAxis } from "@/components/charts/x-axis";
import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { PillGroup } from "@/components/shared/pill-group";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { percent } from "@/features/finance/lib/margin";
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

/** A tile that opens the page its number comes from. */
function TileLink({ href, children }: { href: string; children: React.ReactNode }) {
  return (
    <Link href={href} className="block transition-colors hover:[&>div]:border-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">
      {children}
    </Link>
  );
}

function Tiles({ o }: { o: Overview }) {
  const m = o.money;
  return (
    <div className="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-3">
      {m ? (
        <>
          <TileLink href="/margin">
            <KpiTile
              label="After the pieces"
              icon={TrendingUp}
              value={m.lines > 0 ? formatPaise(m.cm1_paise) : null}
              emptyText="Nothing invoiced"
              hint={m.lines > 0 ? `${percent(m.cm1_paise, m.sales_paise)} of sales${m.unknown_cost > 0 ? `, ${m.unknown_cost} without a cost` : ""}` : undefined}
              className="h-full"
            />
          </TileLink>
          <TileLink href="/profit">
            <KpiTile label="Invoiced sales" icon={Coins} value={m.lines > 0 ? formatPaise(m.sales_paise) : null} emptyText="Nothing invoiced" hint="Before GST, counted at packing" className="h-full" />
          </TileLink>
        </>
      ) : null}
      {o.orders ? (
        <>
          <TileLink href="/orders">
            <KpiTile label="Paid orders" icon={ShoppingBag} value={countText(o.orders.paid)} hint="Paid in these days" className="h-full" />
          </TileLink>
          <TileLink href="/orders">
            <KpiTile label="Pieces sold" icon={Package} value={countText(o.orders.pieces)} hint="In those orders" className="h-full" />
          </TileLink>
          <TileLink href="/orders?status=paid">
            <KpiTile label="Waiting to pack" icon={AlarmClock} value={countText(o.orders.to_pack)} hint="Now, whatever the days" className="h-full" />
          </TileLink>
        </>
      ) : null}
      {o.low !== null ? (
        <TileLink href="/purchase-orders?view=low">
          <KpiTile label="Sizes running low" icon={PackageOpen} value={countText(o.low)} hint="At or under their line, now" className="h-full" />
        </TileLink>
      ) : null}
    </div>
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

function OverviewSkeleton() {
  return (
    <div role="status" aria-busy aria-label="Loading the overview" className="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-3">
      {[0, 1, 2, 3, 4, 5].map((i) => (
        <KpiTileSkeleton key={i} />
      ))}
    </div>
  );
}

/**
 * The business at a glance (Phase 13d): for a range of days, at most six tiles each opening its page, then sales and
 * margin by day, what sold, and where orders went. Each part only for the roles that may see it (the server leaves the
 * rest out); the team's day-to-day tiles stay below.
 */
export function BusinessOverview() {
  const router = useRouter();
  const { params, go } = useListParams();
  const raw = params.get("range");
  const range: RangeKey = RANGES.some((r) => r.value === raw) ? (raw as RangeKey) : "month";
  const [now] = useState(() => new Date());
  const { from, to } = overviewDays(range, now);
  const overview = useOverview(from, to);
  const o = overview.data;
  const nothing = o && !o.orders && o.low === null && !o.money;
  if (nothing) return null;
  return (
    <section aria-label="The business at a glance" className="mb-6 grid gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="font-display text-lg text-foreground">The business</h2>
        <PillGroup label="Days" options={RANGES} value={range} onChange={(v) => go({ range: v === "month" ? "" : v })} />
      </div>
      {overview.isPending ? (
        <OverviewSkeleton />
      ) : overview.isError && !o ? (
        <p role="alert" className="flex items-center gap-2 text-sm text-danger">
          <TriangleAlert aria-hidden className="size-4" strokeWidth={1.5} />
          The overview could not load. The tiles below still work.
        </p>
      ) : o ? (
        <div className={cn("grid gap-4", overview.isFetching && "opacity-80")}>
          <Tiles o={o} />
          {o.money || (o.orders && o.orders.states.length > 0) ? (
            <div className="grid items-start gap-4 lg:grid-cols-3">
              {o.money ? (
                <Section title="Invoiced sales and margin by day" className="lg:col-span-2">
                  <SalesChart m={o.money} />
                </Section>
              ) : null}
              {/* What sold and where orders went stack beside the chart. */}
              <div className="grid content-start gap-4">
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
            </div>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
