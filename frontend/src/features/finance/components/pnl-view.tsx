"use client";

import { ArrowRight, Banknote, Coins, Download, Landmark, Scale, TrendingUp, TriangleAlert, Wallet } from "lucide-react";
import Link from "next/link";
import { useMemo } from "react";

import { Area, AreaChart } from "@/components/charts/area-chart";
import { Grid } from "@/components/charts/grid";
import { ChartTooltip } from "@/components/charts/tooltip";
import { XAxis } from "@/components/charts/x-axis";
import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { MonthStepper } from "@/components/shared/month-stepper";
import { PageHeader } from "@/components/shared/page-header";
import { Panel } from "@/components/shared/panel";
import { PillGroup } from "@/components/shared/pill-group";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";
import { monthLabel, thisMonth } from "@/lib/month";
import { cn } from "@/lib/utils";

import { type Pnl, type PnlMonth, useDownloadPnl, usePnl } from "../api/pnl";
import { percent } from "../lib/margin";

const MONTH = /^\d{4}-\d{2}$/;

/** The financial year a month falls in, by the April it starts in. */
export function yearOf(month: string): number {
  const [y, m] = month.split("-").map(Number);
  return m < 4 ? y - 1 : y;
}

/** The last day of a month, "2026-11-30". */
function lastDay(month: string): string {
  const [y, m] = month.split("-").map(Number);
  return `${month}-${String(new Date(y, m, 0).getDate()).padStart(2, "0")}`;
}

/** Money with its sign before the ₹ ("-₹2,999"), and never "-0". */
export function signed(p: number): string {
  if (p === 0) return formatPaise(0);
  return p < 0 ? `-${formatPaise(-p)}` : formatPaise(p);
}

/** The page while it loads, in its shape. */
export function PnlSkeleton() {
  return (
    <div role="status" aria-busy aria-label="Loading profit and loss" className="grid gap-4">
      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <KpiTileSkeleton key={i} />
        ))}
      </div>
      <Skeleton className="h-56 w-full sm:h-72" />
      {[0, 1, 2, 3, 4, 5].map((i) => (
        <Skeleton key={i} className={cn("h-9", skeletonWidth(i))} />
      ))}
    </div>
  );
}

function Chart({ months }: { months: PnlMonth[] }) {
  const data = useMemo(() => months.map((m) => ({ date: new Date(`${m.month}-01T00:00:00+05:30`), sales: m.net_sales_paise / 100, profit: m.profit_paise / 100 })), [months]);
  const labels = useMemo(() => months.map((m) => monthLabel(m.month).split(" ")[0].slice(0, 3)), [months]);
  if (months.length < 2) return null;
  return (
    <figure aria-label="Sales and profit by month" className="m-0 grid gap-2">
      <div className="h-56 sm:h-72">
        <AreaChart data={data} aspectRatio="auto" className="h-full" margin={{ left: 20, right: 20, top: 16, bottom: 28 }}>
          <Grid horizontal />
          <Area dataKey="sales" fill="var(--chart-1)" stroke="var(--chart-1)" fillOpacity={0.18} strokeWidth={1.5} />
          <Area dataKey="profit" fill="var(--chart-2)" stroke="var(--chart-2)" fillOpacity={0} strokeWidth={1.5} />
          <XAxis numTicks={Math.min(months.length, 6)} labels={labels} />
          <ChartTooltip
            showDatePill={false}
            rows={(p) => [
              { color: "var(--chart-1)", label: "Sales before GST", value: formatPaise(Math.round(Number(p.sales ?? 0) * 100)) },
              { color: "var(--chart-2)", label: "Profit", value: formatPaise(Math.round(Number(p.profit ?? 0) * 100)) },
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
          Profit
        </span>
      </figcaption>
    </figure>
  );
}

/** One line of the statement: what it is, the month and the year, and where it comes from. Red only for a loss: a cost
 * is not a warning. */
function Line({ label, month, year, href, strong, cost }: { label: string; month: number; year: number; href?: string; strong?: boolean; cost?: boolean }) {
  const show = (p: number) => signed(cost ? -p : p);
  return (
    <div className={cn("grid grid-cols-[minmax(0,1fr)_auto_auto] items-baseline gap-x-4 border-b border-border py-2 last:border-b-0", strong && "font-medium")}>
      {href ? (
        <Link href={href} className="inline-flex min-h-11 min-w-0 items-center gap-1.5 text-sm text-foreground underline-offset-4 hover:underline sm:min-h-0">
          {label}
          <ArrowRight aria-hidden className="size-3.5 shrink-0 text-muted-foreground" strokeWidth={1.5} />
        </Link>
      ) : (
        <span className="text-sm text-foreground">{label}</span>
      )}
      <span className={cn("text-right text-sm tabular-nums", !cost && month < 0 && "text-danger")}>{show(month)}</span>
      <span className="w-28 text-right text-sm text-muted-foreground tabular-nums">{show(year)}</span>
    </div>
  );
}

function Statement({ m, total, label }: { m: PnlMonth; total: PnlMonth; label: string }) {
  const yearOfCat = (id: string) => total.expenses.find((c) => c.id === id)?.cost_paise ?? 0;
  return (
    <div className="grid">
      <div aria-hidden className="grid grid-cols-[minmax(0,1fr)_auto_auto] gap-x-4 pb-1 text-[0.62rem] tracking-label text-muted-foreground uppercase">
        <span>Before GST</span>
        <span className="text-right">{monthLabel(m.month)}</span>
        <span className="w-28 text-right">{label}</span>
      </div>
      <Line label="Sales" month={m.sales_paise} year={total.sales_paise} href={`/invoices?from=${m.month}-01&to=${lastDay(m.month)}`} />
      <Line label="Credit notes" month={m.credit_paise} year={total.credit_paise} cost />
      <Line label="Cost of pieces sold" month={m.cost_paise} year={total.cost_paise} href={`/margin?range=365`} cost />
      <Line label="Gross profit" month={m.gross_paise} year={total.gross_paise} strong />
      <Line label="Razorpay fees" month={m.fees_paise} year={total.fees_paise} href={`/payouts?month=${m.month}`} cost />
      {total.expenses.map((c) => (
        <Line
          key={c.id}
          label={c.name}
          month={m.expenses.find((x) => x.id === c.id)?.cost_paise ?? 0}
          year={yearOfCat(c.id)}
          href={`/expenses?month=${m.month}&category=${c.id}`}
          cost
        />
      ))}
      <Line label="Profit" month={m.profit_paise} year={total.profit_paise} strong />
    </div>
  );
}

function Warnings({ m }: { m: PnlMonth }) {
  if (m.cost_unknown === 0 && !m.razorpay_bill) return null;
  return (
    <div className="grid gap-2">
      {m.cost_unknown > 0 ? (
        <Link href="/margin?range=365" className="flex min-h-11 items-start gap-2 border border-border p-3 text-sm text-foreground hover:bg-muted">
          <TriangleAlert aria-hidden className="mt-0.5 size-4 shrink-0" strokeWidth={1.5} />
          {m.cost_unknown === 1 ? "1 piece sold has no cost yet" : `${m.cost_unknown} pieces sold have no cost yet`}, so profit reads higher than it is. Set them on Margin.
        </Link>
      ) : null}
      {m.razorpay_bill ? (
        <Link href={`/expenses?month=${m.month}`} className="flex min-h-11 items-start gap-2 border border-border p-3 text-sm text-foreground hover:bg-muted">
          <TriangleAlert aria-hidden className="mt-0.5 size-4 shrink-0" strokeWidth={1.5} />
          A Razorpay bill is in this month&apos;s expenses while Razorpay&apos;s own fees are counted too. It may count twice: check it on Expenses.
        </Link>
      ) : null}
    </div>
  );
}

function Cash({ m, total, label }: { m: PnlMonth; total: PnlMonth; label: string }) {
  return (
    <Panel title="Cash in and out" icon={Banknote} description="What really moved through the bank, GST included, the day it moved.">
      <div aria-hidden className="grid grid-cols-[minmax(0,1fr)_auto_auto] gap-x-4 pb-1 text-[0.62rem] tracking-label text-muted-foreground uppercase">
        <span>Money</span>
        <span className="text-right">{monthLabel(m.month)}</span>
        <span className="w-28 text-right">{label}</span>
      </div>
      <Line label="Paid in by Razorpay" month={m.cash_in_paise} year={total.cash_in_paise} href={`/payouts?month=${m.month}`} />
      <Line label="Paid out, running costs" month={m.cash_out_paise} year={total.cash_out_paise} href={`/expenses?month=${m.month}`} cost />
      <Line label="Paid out, stock bought" month={m.stock_bought_paise} year={total.stock_bought_paise} href="/purchase-orders" cost />
      <Line
        label="Left over"
        month={m.cash_in_paise - m.cash_out_paise - m.stock_bought_paise}
        year={total.cash_in_paise - total.cash_out_paise - total.stock_bought_paise}
        strong
      />
      <Link href="/expenses?view=balances" className="mt-3 inline-flex min-h-11 items-center gap-1.5 text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-8">
        <Scale aria-hidden className="size-3.5" strokeWidth={1.5} />
        What a partner paid themselves is on Balances
      </Link>
    </Panel>
  );
}

function Tiles({ r }: { r: Pnl }) {
  const t = r.total;
  const cash = t.cash_in_paise - t.cash_out_paise - t.stock_bought_paise;
  return (
    <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
      <KpiTile label="Sales before GST" icon={Coins} value={signed(t.net_sales_paise)} hint="After credit notes, the year so far" />
      <KpiTile label="Gross profit" icon={TrendingUp} value={signed(t.gross_paise)} hint={`${percent(t.gross_paise, t.net_sales_paise)} of sales, after the pieces`} />
      <KpiTile label="Profit" icon={Landmark} value={signed(t.profit_paise)} hint={`${percent(t.profit_paise, t.net_sales_paise)} of sales, after fees and running costs`} />
      <KpiTile label="Cash left over" icon={Wallet} value={signed(cash)} hint="Paid in less paid out, stock included" />
    </div>
  );
}

/**
 * Profit and loss (Phase 13c): a financial year month by month. Sales less credit notes, less the cost of the pieces
 * (Margin's rule), less Razorpay's fees and running costs, never counting a cost twice; then cash in and out. Every
 * line opens where it comes from. Money and costs roles; the download for the CA asks for a fresh code.
 */
export function PnlView() {
  const { params, go } = useListParams();
  const now = thisMonth();
  const asked = params.get("month") ?? "";
  const month = MONTH.test(asked) && asked <= now ? asked : now;
  const year = yearOf(month);
  const pnl = usePnl(year);
  const download = useDownloadPnl();
  const r = pnl.data;
  const thisYear = yearOf(now);
  const shown = r?.months.find((m) => m.month === month) ?? r?.months[r.months.length - 1];
  const yearWords = year === thisYear ? "Year so far" : "The year";

  return (
    <>
      <PageHeader
        title="Profit and loss"
        description="Month by month: what was sold, less what the pieces cost, Razorpay's fees and running costs. Sales count when invoiced, at packing."
        action={
          <div className="flex flex-wrap items-center gap-2">
            <PillGroup
              label="Financial year"
              options={[
                { value: String(thisYear), label: "This year" },
                { value: String(thisYear - 1), label: "Last year" },
              ]}
              value={String(year)}
              onChange={(v) => go({ month: Number(v) === thisYear ? "" : `${Number(v) + 1}-03` })}
            />
            <Button type="button" variant="outline" className="h-11 gap-2 px-3 sm:h-8" disabled={download.isPending || !r} onClick={() => download.mutate(year)}>
              <Download aria-hidden className="size-4" strokeWidth={1.5} />
              {download.isPending ? "Downloading" : "Download for the CA"}
            </Button>
          </div>
        }
      />
      {download.error ? (
        <p role="alert" className="mb-4 text-sm text-danger">
          {errorMessage(download.error)}
        </p>
      ) : null}
      {pnl.isPending ? (
        <PnlSkeleton />
      ) : pnl.isError && !r ? (
        <div className="grid gap-3">
          <p role="alert" className="text-sm text-danger">
            {errorMessage(pnl.error)}
          </p>
          <Button variant="outline" className="h-11 w-fit sm:h-9" onClick={() => void pnl.refetch()}>
            Try again
          </Button>
        </div>
      ) : r && shown ? (
        <div className={cn("grid gap-6", pnl.isFetching && "opacity-80")}>
          <p className="-mt-2 text-xs text-muted-foreground">{r.label}</p>
          <Tiles r={r} />
          <Chart months={r.months} />
          <Panel title="The month" icon={Landmark} description="Each line opens where it comes from.">
            <MonthStepper month={shown.month} onChange={(m) => go({ month: m })} />
            <Warnings m={shown} />
            <div className="mt-3">
              <Statement m={shown} total={r.total} label={yearWords} />
            </div>
          </Panel>
          <Cash m={shown} total={r.total} label={yearWords} />
          <p className="text-xs text-muted-foreground">
            Costs count before GST when the bill says it may be claimed back, else the whole bill, in the month of the bill. Goods, freight and packing on a purchase order and the Stock purchase category are in the cost of pieces, never also a running cost. Razorpay&apos;s fees count before their GST, refunded payments too. Shipping out and marketing are running costs until their own lines come in. To go to the CA with the first real month.
          </p>
        </div>
      ) : null}
    </>
  );
}
