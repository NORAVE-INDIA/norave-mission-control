"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useId, useMemo, useState } from "react";
import { CalendarDays, FilePlus, ListOrdered } from "lucide-react";

import { DateField } from "@/components/shared/date-field";
import { SwipeRow } from "@/components/shared/swipe-row";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Tabs, TabsList, TabsTab } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { useSession } from "@/features/auth/components/session-provider";
import { useDebouncedValue } from "@/hooks/use-debounced-value";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import {
  blankInvoice,
  inputOf,
  useCreateInvoice,
  useDiscardInvoice,
  useInvoicePreview,
  useIssueInvoice,
  useSaveInvoice,
  type Invoice,
  type InvoiceInput,
  type LineTax,
} from "../api/invoices";
import { useSeller, type Seller } from "../api/seller";
import { BUTTON, Field, Section } from "@/components/shared/form-bits";
import { InvoiceBuyer } from "./invoice-buyer";
import { InvoiceLines } from "./invoice-lines";
import { InvoicePaper, type PaperSeller } from "./invoice-paper";

const HSN = /^\d{4}(\d{2}(\d{2})?)?$/;
const STARTS = [
  { value: "blank", label: "Blank" },
  { value: "product", label: "From products" },
  { value: "order", label: "Store order" },
  { value: "amazon_order", label: "Amazon order" },
] as const;

/** The seller block of a draft's preview: the details in force today. */
export function paperSellerOf(s: Seller | undefined): PaperSeller | null {
  const p = s?.profile;
  if (!p) return null;
  return { ...p, signature_id: p.signature?.id ?? null };
}

/** Only lines the engine can work out yet go to the live preview; the rest wait until they are filled in. */
function previewable(v: InvoiceInput) {
  const idx: number[] = [];
  const lines = v.lines.filter((l, i) => {
    const ok = l.description.trim() !== "" && HSN.test(l.hsn) && l.quantity > 0 && l.price_paise > 0 && l.discount_paise <= l.price_paise * l.quantity;
    if (ok) idx.push(i);
    return ok;
  });
  const body: InvoiceInput = { ...blankInvoice(), bill_state: /^\d{2}$/.test(v.bill_state) ? v.bill_state : "", ship_same: v.ship_same, ship_state: /^\d{2}$/.test(v.ship_state) ? v.ship_state : "", lines };
  return { body, idx };
}

type Props = { invoice: Invoice | null; initialSource?: string };

/**
 * A new invoice or a draft: where it came from, the buyer and addresses, the lines, the date and a note, with the
 * tax worked out live and the printed invoice beside it. Issuing asks once, then the invoice can never change.
 */
export function InvoiceEditor({ invoice, initialSource }: Props) {
  const fid = useId();
  const router = useRouter();
  const { can } = useSession();
  const seller = useSeller();
  const [id, setId] = useState<string | null>(invoice?.id ?? null);
  const [v, setV] = useState<InvoiceInput>(() => (invoice ? inputOf(invoice) : blankInvoice(STARTS.some((s) => s.value === initialSource) ? initialSource : "blank")));
  const [saved, setSaved] = useState(() => (invoice ? JSON.stringify(inputOf(invoice)) : ""));
  const [latest, setLatest] = useState<Invoice | null>(invoice);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [message, setMessage] = useState<string | null>(null);
  const [confirm, setConfirm] = useState<Invoice | null>(null);
  const [discarding, setDiscarding] = useState(false);
  const create = useCreateInvoice();
  const save = useSaveInvoice();
  const issue = useIssueInvoice();
  const discard = useDiscardInvoice(id ?? "");
  const busy = create.isPending || save.isPending || issue.isPending || discard.isPending;
  const locked = !can("invoices.issue") || busy;
  const dirty = JSON.stringify(v) !== saved;

  // Leaving or reloading with unsaved changes asks first, so a half filled invoice is not lost by accident.
  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  const set = (k: keyof InvoiceInput) => (value: string) => {
    setV((old) => ({ ...old, [k]: value }));
    setErrors((old) => (old[k] ? { ...old, [k]: "" } : old));
    setMessage(null);
  };
  const setLines = (lines: InvoiceInput["lines"]) => {
    setV((old) => ({ ...old, lines }));
    setMessage(null);
    setErrors((old) => Object.fromEntries(Object.entries(old).filter(([k]) => !k.startsWith("lines"))));
  };

  const pv = useMemo(() => previewable(v), [v]);
  const settled = useDebouncedValue(pv, 350);
  const preview = useInvoicePreview(settled.body);
  const taxes: (LineTax | undefined)[] = v.lines.map(() => undefined);
  settled.idx.forEach((i, k) => {
    if (i < taxes.length) taxes[i] = preview.data?.lines[k];
  });
  const totals = preview.data?.totals ?? { taxable_paise: 0, cgst_paise: 0, sgst_paise: 0, igst_paise: 0, total_paise: 0 };
  const homeState = seller.data?.profile?.state_code ?? "";
  const states = seller.data?.states ?? [];
  const place = v.ship_same ? v.bill_state : v.ship_state;

  const fail = (e: unknown) => {
    if (e instanceof ApiError && e.fields) setErrors(e.fields);
    setMessage(errorMessage(e));
  };

  /** Saves the form as a draft (a new one the first time) and answers the saved draft. */
  const persist = async (): Promise<Invoice> => {
    if (id && !dirty && latest) return latest;
    const inv = id ? await save.mutateAsync({ id, body: v }) : await create.mutateAsync(v);
    if (!id) {
      setId(inv.id);
      // Stay on this page (the dialog may be open), but give it the draft's own address for reload and back.
      window.history.replaceState(null, "", `/invoices/${inv.id}`);
    }
    setSaved(JSON.stringify(v));
    setLatest(inv);
    return inv;
  };

  const onSave = () => {
    setErrors({});
    setMessage(null);
    persist().then(() => setMessage("Draft saved. It has no number until it is issued."), fail);
  };

  const onIssue = () => {
    setErrors({});
    setMessage(null);
    persist().then((inv) => {
      const check = inv.issue;
      if (!check) return;
      if (check.blocker) return setMessage(check.blocker);
      if (Object.keys(check.missing).length > 0) {
        setErrors(check.missing);
        return setMessage("Fill in the highlighted fields before issuing.");
      }
      if (check.duplicate) return setMessage(`Invoice ${check.duplicate} was already issued for this order. Cancel it first if it was a mistake.`);
      setConfirm(inv);
    }, fail);
  };

  const doIssue = () => {
    if (!confirm) return;
    issue.mutateAsync(confirm.id).then(
      (inv) => {
        setConfirm(null);
        router.replace(`/invoices/${inv.id}`);
      },
      (e) => {
        setConfirm(null);
        fail(e);
      },
    );
  };

  const order = v.source === "order" || v.source === "amazon_order";
  const blocker = seller.data && (!seller.data.profile ? "Fill in the seller details before the first invoice." : !seller.data.profile.signature ? "Add a signature in the seller details before issuing." : "");

  return (
    <div className="grid gap-6 2xl:grid-cols-[minmax(0,1fr)_minmax(0,40rem)]">
      <div className="flex min-w-0 flex-col gap-5">
        {blocker ? (
          <p className="border border-border bg-surface px-4 py-3 text-sm text-foreground">
            {blocker}{" "}
            <Link href="/invoices/seller" className="underline underline-offset-4">
              Open seller details
            </Link>
          </p>
        ) : null}

        <Section title="Start" icon={FilePlus} text="Where this sale came from.">
          <SwipeRow watch={v.source}>
          <Tabs className="shrink-0" value={v.source} onValueChange={(s) => !locked && setV((old) => ({ ...old, source: String(s), reference: s === "order" || s === "amazon_order" ? old.reference : "" }))}>
            <TabsList aria-label="Where this sale came from" className="w-max">
              {STARTS.map((s) => (
                <TabsTab key={s.value} value={s.value} disabled={locked}>
                  {s.label}
                </TabsTab>
              ))}
            </TabsList>
          </Tabs>
          </SwipeRow>
          {order ? (
            <div className="grid gap-2">
              <Field
                id={`${fid}-ref`}
                label={v.source === "amazon_order" ? "Amazon order number" : "Order number"}
                value={v.reference}
                onChange={set("reference")}
                error={errors.reference}
                placeholder={v.source === "amazon_order" ? "402-1234567-1234567" : undefined}
                max={40}
                disabled={locked}
                className="sm:max-w-sm"
              />
              {v.source === "amazon_order" ? (
                <p className="border border-border bg-surface px-4 py-3 text-sm text-foreground">
                  Amazon may already have issued an invoice for this sale. Check the order in Seller Central first, because a second invoice counts the same sale twice in GST.
                </p>
              ) : null}
              {latest?.issue?.duplicate ? <p className="text-sm text-danger">Invoice {latest.issue.duplicate} was already issued for this order.</p> : null}
            </div>
          ) : null}
        </Section>

        <InvoiceBuyer v={v} set={set} setShipSame={(same) => setV((old) => ({ ...old, ship_same: same }))} errors={errors} states={states} homeState={homeState} disabled={locked} />

        <Section title="Lines" icon={ListOrdered} text="Prices include GST. The tax is taken out of them, line by line, after any discount.">
          <InvoiceLines lines={v.lines} taxes={taxes} errors={errors} disabled={locked} onChange={setLines} />
          <dl className="grid grid-cols-[1fr_auto] gap-x-6 gap-y-1 border-t border-border pt-3 text-sm sm:ml-auto sm:min-w-72" aria-live="polite">
            <dt className="text-muted-foreground">Taxable value</dt>
            <dd className="text-right tabular-nums">{formatPaise(totals.taxable_paise)}</dd>
            <dt className="text-muted-foreground">{preview.data?.interstate ? "IGST" : "CGST and SGST"}</dt>
            <dd className="text-right tabular-nums">{formatPaise(totals.cgst_paise + totals.sgst_paise + totals.igst_paise)}</dd>
            <dt className="font-medium">Total</dt>
            <dd className="text-right font-medium tabular-nums">{formatPaise(totals.total_paise)}</dd>
          </dl>
        </Section>

        <Section title="Date and note" icon={CalendarDays}>
          <div className="grid gap-x-4 gap-y-3 md:grid-cols-2">
            <div className="grid min-w-0 content-start gap-1.5">
              <Label htmlFor={`${fid}-date`}>Invoice date</Label>
              <DateField
                id={`${fid}-date`}
                label="Invoice date"
                placeholder="The day it is issued"
                clearable
                value={v.invoice_date}
                min={latest?.issue?.min_date}
                max={latest?.issue?.today}
                disabled={locked}
                invalid={!!errors.invoice_date}
                describedBy={`${fid}-date-note`}
                onChange={set("invoice_date")}
              />
              <p id={`${fid}-date-note`} className={cn("text-xs", errors.invoice_date ? "text-danger" : "text-muted-foreground")}>
                {errors.invoice_date || "Leave empty for the day it is issued."}
              </p>
            </div>
            <div className="grid min-w-0 content-start gap-1.5 md:col-span-2">
              <Label htmlFor={`${fid}-notes`}>Note on the invoice</Label>
              <Textarea id={`${fid}-notes`} value={v.notes} maxLength={300} rows={2} disabled={locked} aria-invalid={!!errors.notes} onChange={(e) => set("notes")(e.target.value)} />
              <p className={cn("text-xs", errors.notes ? "text-danger" : "text-muted-foreground")}>{errors.notes || "Optional. Printed above the terms."}</p>
            </div>
          </div>
        </Section>

        <div className="sticky bottom-0 z-10 -mx-4 flex flex-col gap-2 border-t border-border bg-background/95 px-4 py-3 backdrop-blur-md sm:-mx-6 sm:flex-row sm:items-center sm:justify-between sm:px-6 lg:-mx-8 lg:px-8">
          <p role="status" aria-live="polite" className="text-sm text-muted-foreground empty:hidden sm:min-h-5 sm:empty:block">
            {message ?? (dirty ? "Not saved yet." : id ? "Draft saved." : "")}
          </p>
          <div className="grid grid-cols-2 gap-2 sm:flex sm:flex-row">
            {id ? (
              <Button type="button" variant="ghost" className={cn(BUTTON, "order-last col-span-2 sm:order-none sm:col-auto")} disabled={locked} onClick={() => setDiscarding(true)}>
                Discard draft
              </Button>
            ) : null}
            <Button type="button" variant="outline" className={BUTTON} disabled={locked || (!dirty && !!id)} onClick={onSave}>
              {create.isPending || save.isPending ? "Saving" : "Save draft"}
            </Button>
            <Button type="button" className={BUTTON} disabled={locked} onClick={onIssue}>
              {issue.isPending ? "Issuing" : "Issue invoice"}
            </Button>
          </div>
        </div>
      </div>

      <div className="min-w-0 2xl:sticky 2xl:top-4 2xl:self-start">
        <h2 className="mb-2 text-xs tracking-[0.2em] text-muted-foreground uppercase">How it prints</h2>
        <InvoicePaper
          seller={paperSellerOf(seller.data)}
          sellerPending={seller.isPending}
          status="draft"
          number={null}
          date={v.invoice_date || null}
          input={v}
          placeCode={place}
          placeName={states.find((s) => s.code === place)?.name ?? ""}
          interstate={preview.data?.interstate ?? false}
          lines={v.lines.map((l, i) => {
            const t = taxes[i];
            return { ...l, rate_bp: t?.rate_bp ?? l.rate_bp, taxable_paise: t?.taxable_paise ?? 0, cgst_paise: t?.cgst_paise ?? 0, sgst_paise: t?.sgst_paise ?? 0, igst_paise: t?.igst_paise ?? 0, total_paise: t?.gross_paise ?? 0 };
          })}
          totals={totals}
          words={preview.data?.amount_words ?? "Rupees Zero Only"}
          hsn={preview.data?.hsn_summary ?? []}
        />
      </div>

      <ConfirmDialog
        open={confirm !== null}
        onOpenChange={(o) => !o && setConfirm(null)}
        title="Issue this invoice?"
        description={confirm ? `Issue ${confirm.issue?.next_number ?? "the next number"} for ${formatPaise(confirm.totals.total_paise)} to ${confirm.buyer_name}? An issued invoice cannot be changed.` : ""}
        confirmLabel="Issue invoice"
        pendingLabel="Issuing"
        pending={issue.isPending}
        onConfirm={doIssue}
      />
      <ConfirmDialog
        open={discarding}
        onOpenChange={setDiscarding}
        title="Discard this draft?"
        description="It gets no number and leaves the list. It can still be found with the Discarded filter."
        confirmLabel="Discard draft"
        pendingLabel="Discarding"
        pending={discard.isPending}
        destructive
        error={discard.error ? errorMessage(discard.error) : null}
        onConfirm={() => discard.mutateAsync().then(() => { setDiscarding(false); router.push("/invoices"); }, () => undefined)}
      />
    </div>
  );
}
