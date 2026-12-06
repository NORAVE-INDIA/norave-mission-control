"use client";

import { Calculator, CalendarSync, Download, FileSpreadsheet, FileText, FileType, Landmark, Plus, ReceiptIndianRupee, Scale } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";

import { BarList, BarListSkeleton } from "@/components/charts/bar-list";
import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { MonthStepper } from "@/components/shared/month-stepper";
import { DebouncedSearch } from "@/components/shared/debounced-search";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { dayLabel } from "@/components/shared/date-field";
import { EmptyState } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { PageHeader } from "@/components/shared/page-header";
import { Pagination } from "@/components/shared/pagination";
import { PxSelect } from "@/components/shared/px-select";
import { Button, buttonVariants } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useSession } from "@/features/auth/components/session-provider";
import { MarkAllSeen, NewsElsewhere, RowDot } from "@/features/news/components/news-bits";
import { errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { type Expense, type ExpenseLine, type ExpenseList, type MonthFormat, useDownloadExpenses, useExpense, useExpenses } from "../api/expenses";
import { monthLabel, thisMonth } from "../lib/expense";
import { BalancesView } from "./balances-view";
import { CreditView } from "./credit-view";
import { ExpenseSheet, type QuickStart } from "./expense-sheet";
import { QuickAddSheet } from "./quick-add-sheet";
import { RecurringView } from "./recurring-view";

const VIEWS = [
  { value: "expenses", label: "Expenses", icon: ReceiptIndianRupee },
  { value: "balances", label: "Balances", icon: Scale },
  { value: "recurring", label: "Recurring", icon: CalendarSync },
] as const;
// Input credit (11d): the month's GST credit, for owners, admins and finance only.
const MONEY_VIEWS = [...VIEWS, { value: "credit", label: "Input credit", icon: Landmark }] as const;

const MONTH = /^\d{4}-(0[1-9]|1[0-2])$/;

function paidBy(r: ExpenseLine): string {
  return r.paid_by === "partner" ? r.paid_by_name : "The company";
}

const COLUMNS: Column<ExpenseLine>[] = [
  { id: "day", header: "Day", cell: (r) => <span className="text-sm tabular-nums">{dayLabel(r.expense_date)}</span> },
  {
    id: "vendor",
    header: "Who was paid",
    cell: (r) => (
      <span className="grid">
        <span className="inline-flex items-center gap-2 text-sm text-foreground">
          {r.vendor_name}
          <RowDot tab="/expenses" row={r.id} />
        </span>
        {r.description ? <span className="text-xs text-muted-foreground">{r.description}</span> : null}
      </span>
    ),
  },
  { id: "category", header: "Category", cell: (r) => <span className="text-sm">{r.category_name}</span> },
  { id: "paid", header: "Paid by", cell: (r) => <span className="text-sm">{paidBy(r)}</span> },
  { id: "amount", header: "Amount", className: "text-right", cell: (r) => <span className="text-sm tabular-nums">{formatPaise(r.total_paise)}</span> },
];

/** An expense on a phone: the whole card opens it. */
function ExpenseCard({ row, onOpen }: { row: ExpenseLine; onOpen: () => void }) {
  return (
    <button type="button" onClick={onOpen} className="grid w-full gap-1 text-left">
      <span className="flex items-baseline justify-between gap-3">
        <span className="inline-flex min-w-0 items-center gap-2 text-sm text-foreground">
          <span className="truncate">{row.vendor_name}</span>
          <RowDot tab="/expenses" row={row.id} />
        </span>
        <span className="text-sm tabular-nums">{formatPaise(row.total_paise)}</span>
      </span>
      <span className="text-xs text-muted-foreground">
        {dayLabel(row.expense_date)}, {row.category_name}, paid by {row.paid_by === "partner" ? row.paid_by_name : "the company"}
      </span>
    </button>
  );
}

/** The month's tiles: spent, its GST, the asking partner's share and how many. */
function MonthTiles({ list }: { list: ExpenseList }) {
  const m = list.month;
  return (
    <div className="mb-6 grid grid-cols-2 gap-3 lg:grid-cols-4">
      <KpiTile label="Spent" value={formatPaise(m.total_paise)} hint={monthLabel(m.month)} />
      <KpiTile label="GST on the bills" value={formatPaise(m.gst_paise)} hint="On bills that show it" />
      {m.share_paise !== null ? <KpiTile label="Your share" value={formatPaise(m.share_paise)} hint="Your part of the month" /> : null}
      <KpiTile label="Expenses" value={String(m.expenses)} hint="Recorded in the month" />
    </div>
  );
}

const FORMATS: { value: MonthFormat; label: string; hint: string; icon: typeof FileText }[] = [
  { value: "pdf", label: "PDF", hint: "To read, print or send", icon: FileText },
  { value: "csv", label: "Spreadsheet", hint: "For the accountant", icon: FileSpreadsheet },
  { value: "md", label: "Markdown", hint: "Plain text with tables", icon: FileType },
];

/**
 * Where the month's money went (9e3): a bar per category, largest first; a bar shows that category's expenses (tap it
 * again for every category). Download the month saves it as a PDF, a spreadsheet or Markdown after a fresh code.
 */
function MonthSpread({ list, category, onPick }: { list: ExpenseList; category: string; onPick: (id: string) => void }) {
  const download = useDownloadExpenses();
  const m = list.month;
  if (m.by_category.length === 0) return null;
  return (
    <section aria-labelledby="exp-where" className="mb-6 grid gap-2 border border-border p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="exp-where" className="font-display text-lg">
          Where it went in {monthLabel(m.month)}
        </h2>
        <DropdownMenu>
          <DropdownMenuTrigger render={<Button type="button" variant="outline" className="h-11 gap-2 sm:h-9" disabled={download.isPending} />}>
            <Download aria-hidden strokeWidth={1.5} />
            {download.isPending ? "Preparing" : "Download the month"}
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-64">
            {FORMATS.map((f) => (
              <DropdownMenuItem key={f.value} className="min-h-11 gap-3 px-2 md:min-h-9" onClick={() => download.mutate({ month: m.month, format: f.value })}>
                <f.icon aria-hidden strokeWidth={1.5} />
                <span className="grid">
                  <span>{f.label}</span>
                  <span className="text-xs text-muted-foreground">{f.hint}</span>
                </span>
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      {download.error ? (
        <p role="alert" className="text-sm text-danger">
          {errorMessage(download.error)}
        </p>
      ) : null}
      <BarList
        label={`Spent by category in ${monthLabel(m.month)}`}
        items={m.by_category.map((c) => ({
          key: c.category_id,
          label: c.name,
          value: c.total_paise,
          valueText: formatPaise(c.total_paise),
          hint: c.expenses === 1 ? "1 expense" : `${c.expenses} expenses`,
        }))}
        // A category with nothing this month lights no bar and dims none.
        selected={m.by_category.some((c) => c.category_id === category) ? category : undefined}
        onSelect={(id) => onPick(id === category ? "" : id)}
      />
    </section>
  );
}

/** The page while it loads, in the shape it will have. */
export function ExpensesSkeleton() {
  return (
    <div aria-busy aria-label="Loading expenses">
      <div className="mb-6 grid grid-cols-2 gap-3 lg:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <KpiTileSkeleton key={i} />
        ))}
      </div>
      <div className="mb-6 border border-border p-4">
        <BarListSkeleton />
      </div>
      <div className="border border-border">
        <EntityTableSkeleton columns={COLUMNS.length} />
      </div>
    </div>
  );
}

/** The sheet while an expense is read, in the shape of the form, so a tap on a search result shows it opening. */
function OpeningSheet({ onClose }: { onClose: () => void }) {
  return (
    <DetailSheet open onOpenChange={(o) => !o && onClose()} title="Opening the expense">
      <div aria-busy aria-label="Loading the expense" className="grid gap-5 p-4 sm:p-5">
        {[0, 1, 2, 3, 4, 5].map((i) => (
          <div key={i} className="grid gap-2">
            <Skeleton className="h-3 w-24" />
            <Skeleton className={cn("h-9", skeletonWidth(i))} />
          </div>
        ))}
      </div>
    </DetailSheet>
  );
}

/** An expense opened from the list or a link, read in full. */
function OpenExpense({ id, list, onClose, onOpen }: { id: string; list: ExpenseList; onClose: () => void; onOpen: (id: string) => void }) {
  const x = useExpense(id);
  if (x.error) {
    return (
      <p role="alert" className="mt-4 flex flex-wrap items-center gap-x-3 text-sm text-danger">
        {errorMessage(x.error)}
        <Button type="button" variant="link" className="h-11 px-0 sm:h-9" onClick={onClose}>
          Back to the expenses
        </Button>
      </p>
    );
  }
  if (!x.data) return <OpeningSheet onClose={onClose} />;
  return <ExpenseSheet key={x.data.id} expense={x.data} list={list} open onOpenChange={(o) => !o && onClose()} onOpenOther={onOpen} />;
}

/**
 * Expenses (Phase 9b): the company's costs month by month, each split between the partners when saved. Owners, admins,
 * finance and every partner open it; a partner without money rights changes only what they added or paid. The month,
 * filters, search, page and the open expense live in the address, so a link or the search bar opens them.
 */
export function ExpensesView() {
  const { can, session } = useSession();
  const mayAdd = can("expenses.manage");
  // Owners, admins and finance by role look after every expense; a partner with another role only their own.
  const money = ["owner", "admin", "finance"].includes(session.user.role);
  const { params, page, size, go } = useListParams();
  const now = thisMonth();
  const asked = params.get("month") ?? "";
  // A month still to come has nothing in it: the address falls back to this month.
  const month = MONTH.test(asked) && asked <= now ? asked : now;
  const category = params.get("category") ?? "";
  const partner = params.get("partner") ?? "";
  const q = params.get("q") ?? "";
  const open = params.get("expense");
  const shownView = params.get("view");
  const view = shownView === "balances" || shownView === "recurring" || (money && shownView === "credit") ? shownView : "expenses";
  const list = useExpenses({ month, category, partner, q, page, size });
  const [making, setMaking] = useState(0);
  // Quick add first (9e1); More details opens the full form with what was typed.
  const [quick, setQuick] = useState(false);
  const [start, setStart] = useState<QuickStart | undefined>(undefined);
  const [added, setAdded] = useState<Expense | null>(null);
  useEffect(() => {
    if (!added) return;
    const t = window.setTimeout(() => setAdded(null), 20000);
    return () => window.clearTimeout(t);
  }, [added]);
  const data = list.data;
  const filtered = Boolean(category || partner || q);
  const setOpen = (id: string | null) => go({ expense: id ?? "" });
  const noPartners = data !== undefined && data.partners.length === 0;
  // A page past the end (the last row on it deleted, or an old link) goes back to the first page.
  const pastEnd = data !== undefined && !list.isPlaceholderData && data.items.length === 0 && data.total > 0 && page > 1;
  useEffect(() => {
    if (pastEnd) go({ page: "" });
  }, [pastEnd, go]);

  return (
    <>
      <PageHeader
        title="Expenses"
        description="What the company spends, month by month. Each expense is split between the partners when it is saved, and a deleted one stays readable with its reason."
        action={
          <div className="flex flex-wrap items-center gap-2">
            <MarkAllSeen tab="/expenses" />
            {can("money.view") && can("costs.view") ? (
              // Where these running costs land: the month's profit and loss (13c).
              <Link href={`/profit?month=${month}`} className={cn(buttonVariants({ variant: "outline" }), "h-11 gap-2 px-3 sm:h-9")}>
                <Calculator aria-hidden className="size-4" strokeWidth={1.5} />
                Profit and loss
              </Link>
            ) : null}
            {mayAdd ? (
              <Button type="button" className="h-11 gap-2 sm:h-9" disabled={!data || noPartners} onClick={() => { setAdded(null); setQuick(true); }}>
                <Plus aria-hidden strokeWidth={1.5} />
                New expense
              </Button>
            ) : null}
          </div>
        }
      />
      {noPartners ? (
        <p className="mb-4 text-sm text-muted-foreground">
          Expenses are split between the partners, so the partners come first.{" "}
          {can("partners.manage") ? (
            <Link href="/partners" className="text-foreground underline underline-offset-4">
              Choose them on Partners
            </Link>
          ) : (
            "The owner chooses them on Partners."
          )}
        </p>
      ) : null}
      {/* Always there and filled when an expense is added, so screen readers say it. */}
      <div role="status" aria-live="polite">
        {added ? (
          <p className="mb-4 flex flex-wrap items-center gap-x-3 border border-border bg-surface px-4 py-2 text-sm">
            <span>
              Added {formatPaise(added.total_paise)} to {added.vendor_name}.
            </span>
            <Button type="button" variant="link" className="h-11 px-0 sm:h-9" onClick={() => { setAdded(null); setOpen(added.id); }}>
              Change it
            </Button>
          </p>
        ) : null}
      </div>
      <ChoiceToggle
        label="Show"
        options={money ? MONEY_VIEWS : VIEWS}
        value={view}
        onChange={(v) => go({ view: v === "expenses" ? "" : v, page: "" })}
        className={money ? "mb-4 max-w-2xl grid-cols-2 sm:grid-cols-4" : "mb-4 max-w-md grid-cols-3"}
      />
      {view === "credit" ? (
        <CreditView month={month} onMonth={(m) => go({ month: m })} onOpen={setOpen} />
      ) : view === "balances" ? (
        <BalancesView mayRecord={mayAdd} />
      ) : view === "recurring" ? (
        data ? (
          <RecurringView list={data} mayAdd={mayAdd} money={money} />
        ) : list.error ? (
          <div className="grid gap-3">
            <p role="alert" className="text-sm text-danger">
              {errorMessage(list.error)}
            </p>
            <Button variant="outline" className="h-11 w-fit sm:h-9" onClick={() => void list.refetch()}>
              Try again
            </Button>
          </div>
        ) : (
          <ExpensesSkeleton />
        )
      ) : (
        <>
          <MonthStepper month={month} onChange={(m) => go({ month: m, page: "" })} />
          {list.isPending || pastEnd ? (
            <ExpensesSkeleton />
          ) : list.error ? (
            <div className="grid gap-3">
              <p role="alert" className="text-sm text-danger">
                {errorMessage(list.error)}
              </p>
              <Button variant="outline" className="h-11 w-fit sm:h-9" onClick={() => void list.refetch()}>
                Try again
              </Button>
            </div>
          ) : (
            <div className={cn("transition-opacity duration-150", list.isPlaceholderData && "opacity-60")}>
              <MonthTiles list={list.data} />
              <MonthSpread list={list.data} category={category} onPick={(id) => go({ category: id, page: "" })} />
              <div className="mb-4 grid gap-3 md:grid-cols-[minmax(0,1fr)_14rem_12rem] md:items-end">
                <DebouncedSearch value={q} onCommit={(v) => go({ q: v, page: "" })} label="Search expenses" placeholder="Who was paid, bill or amount" className="min-w-0" />
                <PxSelect
                  label="Category"
                  value={category}
                  onChange={(v) => go({ category: v, page: "" })}
                  items={[{ value: "", label: "Every category" }, ...list.data.categories.map((c) => ({ value: c.id, label: c.name }))]}
                  className="h-11 sm:h-9"
                />
                <PxSelect
                  label="Partner"
                  value={partner}
                  onChange={(v) => go({ partner: v, page: "" })}
                  items={[{ value: "", label: "Every partner" }, ...list.data.partners.map((p) => ({ value: p.id, label: p.me ? `${p.name} (you)` : p.name }))]}
                  className="h-11 sm:h-9"
                />
              </div>
              {q ? <p className="-mt-2 mb-4 text-xs text-muted-foreground">Searching every month. The tiles stay on {monthLabel(month)}.</p> : null}
              {list.data.items.length === 0 ? (
                <div className="border border-border">
                  <EmptyState
                    icon={ReceiptIndianRupee}
                    title={filtered ? "No expense matches" : "No expenses this month"}
                    text={filtered ? "Try other words, another category or every partner." : mayAdd ? "Add the first with New expense." : "Expenses appear here once a partner or finance adds one."}
                  />
                </div>
              ) : (
                <>
                  {/* A recurring cost that paused itself lives under Recurring, not in this list. */}
                  <NewsElsewhere tab="/expenses" shown={list.data.items.map((r) => r.id)} onOpen={(row) => (row.startsWith("recurring-") ? go({ view: "recurring", page: "" }) : setOpen(row))} />
                  <EntityTable label="Expenses" columns={COLUMNS} rows={list.data.items} rowKey={(r) => r.id} onRowClick={(r) => setOpen(r.id)} renderCard={(r) => <ExpenseCard row={r} onOpen={() => setOpen(r.id)} />} />
                  <Pagination page={page} size={size} total={list.data.total} onPageChange={(p) => go({ page: String(p) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
                </>
              )}
            </div>
          )}
        </>
      )}
      {open && data ? <OpenExpense id={open} list={data} onClose={() => setOpen(null)} onOpen={setOpen} /> : null}
      {quick && data ? (
        <QuickAddSheet
          list={data}
          onClose={() => setQuick(false)}
          onAdded={(x) => { setQuick(false); setAdded(x); }}
          onMore={(s) => { setQuick(false); setStart(s); setMaking((n) => n + 1); }}
          onOpenOther={(id) => { setQuick(false); setOpen(id); }}
        />
      ) : null}
      {making > 0 && data ? (
        <ExpenseSheet key={`new-${making}`} expense={null} list={data} start={start} open onOpenChange={(o) => !o && setMaking(0)} onOpenOther={(id) => { setMaking(0); setOpen(id); }} />
      ) : null}
    </>
  );
}
