"use client";

import { ExternalLink, PackageCheck, ScanBarcode } from "lucide-react";
import { useCallback, useEffect, useId, useRef, useState } from "react";

import { BarcodeScanner } from "@/components/shared/barcode-scanner";
import { DateField } from "@/components/shared/date-field";
import { FormModal } from "@/components/shared/form-modal";
import { PriceInput } from "@/components/shared/price-input";
import { PxSelect } from "@/components/shared/px-select";
import { TitleIcon } from "@/components/shared/title-icon";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useSession } from "@/features/auth/components/session-provider";
import { useDelivery } from "@/features/delivery/api/delivery";
import { env } from "@/lib/env";
import { formatDateIst, formatStamp } from "@/lib/format";
import { readBarcode } from "@/lib/barcode";
import { formatPaise } from "@/lib/money";
import { pushScanTarget } from "@/lib/scan/handheld";
import { cn } from "@/lib/utils";

import { type BoxBody, type ShipBody, type TrackingBody, useOrderStep } from "../api/hooks";
import type { Line, OrderDetail } from "../api/schemas";
import { piecesText, todayIst } from "../lib/orders";
import { type Counts, lineDone, scanIntoBox } from "../lib/pack-scan";
import { BookingFacts, BookShiprocket } from "./order-booking";
import { type BoxDraft, BoxFields, BoxLine, boxBody, EMPTY_BOX } from "./order-box";
import { HoldBar } from "./order-hold";
import { type Done, type Errors, errorsOf, FieldNote } from "./order-parts";

/** Pack, dispatch and delivered on the order (S10a1-1). Packing a real order issues its GST invoice (13c-1), shown in
 * the order's Invoice part; the rest of the parcel's papers come with step 13c-2. */

const BUTTON = "h-11 px-4 sm:h-9";

function Note({ children, tone = "muted" }: { children: React.ReactNode; tone?: "muted" | "danger" }) {
  return <p role={tone === "danger" ? "alert" : undefined} className={cn("text-sm", tone === "danger" ? "text-danger" : "text-muted-foreground")}>{children}</p>;
}

function batchLabel(n: number): string {
  return `Batch ${String(n).padStart(2, "0")}`;
}

/**
 * One line to fill before the order is packed (Phase 3). A size with a barcode fills as its pieces are scanned, with
 * Count by hand for a torn label; a size without one is ticked by hand.
 */
function PackLine({ line, count, disabled, onCount }: { line: Line; count: number; disabled: boolean; onCount: (n: number) => void }) {
  const id = useId();
  const done = count >= line.quantity;
  const what = [line.size, line.colour, line.quantity > 1 ? `${line.quantity} pieces` : "", line.sku, piecesText(line.piece_nos)].filter(Boolean).join(", ");
  const about = (
    <>
      <span className="text-sm text-foreground">{line.product_name}</span>
      <span className="text-xs text-muted-foreground">{what}</span>
      {!line.arrived ? <span className="text-xs text-danger">Waiting for {batchLabel(line.batch_number)} to arrive</span> : null}
    </>
  );
  if (!line.barcode) {
    return (
      <li className="flex items-start gap-3 border-b border-border py-2.5 last:border-b-0">
        <Checkbox id={id} checked={done} disabled={disabled} onCheckedChange={(c) => onCount(c === true ? line.quantity : 0)} className="mt-0.5" />
        <Label htmlFor={id} className="grid gap-0.5 font-normal">
          {about}
          <span className="text-xs text-muted-foreground">No barcode on this size, so tick it as it goes in.</span>
        </Label>
      </li>
    );
  }
  return (
    <li className="flex flex-wrap items-start justify-between gap-3 border-b border-border py-2.5 last:border-b-0">
      <span className="grid gap-0.5">{about}</span>
      <span className="flex items-center gap-3">
        <span className={cn("text-sm tabular-nums", done ? "text-foreground" : "text-muted-foreground")} aria-label={`${count} of ${line.quantity} scanned`}>
          {done ? <PackageCheck aria-hidden strokeWidth={1.5} className="mr-1 inline size-4" /> : null}
          {count} of {line.quantity}
        </span>
        {!done && !disabled ? (
          <button type="button" onClick={() => onCount(line.quantity)} className="inline-flex min-h-11 items-center text-xs text-foreground underline underline-offset-4 sm:min-h-8">
            Count by hand
          </button>
        ) : null}
        {count > 0 && !disabled ? (
          <button type="button" onClick={() => onCount(0)} className="inline-flex min-h-11 items-center text-xs text-muted-foreground underline underline-offset-4 sm:min-h-8">
            Start again
          </button>
        ) : null}
      </span>
    </li>
  );
}

function PackStep({ order, allowed, onDone, box, setBox }: { order: OrderDetail; allowed: boolean; onDone: Done; box: BoxDraft; setBox: (b: BoxDraft) => void }) {
  const [counts, setCounts] = useState<Counts>({});
  const [said, setSaid] = useState<{ text: string; ok: boolean } | null>(null);
  const [camera, setCamera] = useState(false);
  const [errors, setErrors] = useState<Errors>({});
  const pack = useOrderStep<{ version: number; box: BoxBody }>("pack");
  const waiting = order.lines.filter((l) => !l.arrived);
  const all = order.lines.every((l) => lineDone(l, counts));
  const scanning = order.lines.some((l) => l.barcode);
  // The newest counts, for scans that arrive one after another before the screen catches up.
  const countsRef = useRef<Counts>({});
  const packing = useRef(false);
  useEffect(() => {
    packing.current = pack.isPending;
  }, [pack.isPending]);
  const onScan = useCallback(
    (raw: string) => {
      if (packing.current) return; // a stray scan while Mark packed saves changes nothing
      const { code } = readBarcode(raw);
      if (!code) {
        setSaid({ text: "That is not a barcode Mission Control reads. Check the number on the label.", ok: false });
        return;
      }
      const r = scanIntoBox(order.lines, countsRef.current, code);
      countsRef.current = r.counts;
      setCounts(r.counts);
      setSaid({ text: r.said, ok: r.ok });
      if (r.ok) navigator.vibrate?.(40);
    },
    [order.lines],
  );
  // A handheld scanner fills the box while this step is open; the camera sheet takes over while it is open.
  useEffect(() => (allowed && scanning ? pushScanTarget(onScan) : undefined), [allowed, scanning, onScan]);
  const setLine = (l: Line, n: number) => {
    const next = { ...countsRef.current, [l.id]: n };
    countsRef.current = next;
    setCounts(next);
    setSaid(null); // the last scan's words no longer fit after a count by hand or Start again
  };
  const submit = () => {
    setErrors({});
    pack.mutate(
      { id: order.id, body: { version: order.version, box: boxBody(box) } },
      {
        onSuccess: (m) => onDone(m.invoice_number ? `Packed, with tax invoice ${m.invoice_number}. Print it from Invoice below.` : "Packed. It now waits in Packed to be dispatched."),
        onError: (e) => setErrors(errorsOf(e)),
      },
    );
  };
  return (
    <div className="grid gap-3">
      {order.address?.note ? <p className="border-l-2 border-foreground pl-3 text-sm text-foreground">From the shopper: {order.address.note}</p> : null}
      <Note>
        {!allowed
          ? "Each piece is checked as it goes into the box, by scanning or ticking it."
          : scanning
            ? "Scan each piece as it goes into the box, with a handheld scanner or Scan. A wrong size is stopped before the box closes."
            : "Tick each piece as it goes into the box."}{" "}
        Mark packed opens when every piece is in.
      </Note>
      {order.gift ? (
        <p className="border-l-2 border-foreground pl-3 text-sm text-foreground">
          A gift, so no prices go in the box. The invoice travels in a sleeve outside it{order.gift_has_note ? ", and the gift card goes in with the pieces" : ""}.
        </p>
      ) : null}
      <Note>
        {order.is_test
          ? "This is a test order, so packing gives a test copy of its invoice, never an invoice number."
          : `Mark packed also issues the order's GST invoice, dated today, ${order.gift ? "for the sleeve outside the box" : "to go inside the parcel"}.`}
      </Note>
      {allowed && scanning ? (
        <Button type="button" variant="outline" className={cn(BUTTON, "justify-self-start")} disabled={pack.isPending} onClick={() => setCamera(true)}>
          <ScanBarcode aria-hidden strokeWidth={1.5} />
          Scan
        </Button>
      ) : null}
      {said ? (
        <p role={said.ok ? "status" : "alert"} className={cn("text-sm", said.ok ? "text-foreground" : "text-danger")}>
          {said.text}
        </p>
      ) : null}
      <ul aria-label="Pieces to pack">
        {order.lines.map((l) => (
          <PackLine key={l.id} line={l} count={counts[l.id] ?? 0} disabled={!allowed || pack.isPending} onCount={(n) => setLine(l, n)} />
        ))}
      </ul>
      {allowed ? <BoxFields value={box} onChange={setBox} errors={errors} disabled={pack.isPending} /> : null}
      {waiting.length > 0 ? <Note tone="danger">This order can be packed once {batchLabel(waiting[0].batch_number)} has arrived and is received under Batches.</Note> : null}
      {errors.form ? <Note tone="danger">{errors.form}</Note> : null}
      {allowed ? (
        <Button type="button" className={cn(BUTTON, "justify-self-start")} disabled={!all || waiting.length > 0 || pack.isPending} onClick={submit}>
          {pack.isPending ? "Saving" : "Mark packed"}
        </Button>
      ) : null}
      <BarcodeScanner open={camera} onClose={() => setCamera(false)} onRead={onScan} reading={!all} title="Pack by scanning" description="Scan each piece as it goes into the box.">
        {said ? <p className={cn("text-sm", said.ok ? "text-foreground" : "text-danger")}>{said.text}</p> : null}
        {all ? <p className="text-sm text-foreground">Every piece is in. Close this and press Mark packed.</p> : null}
      </BarcodeScanner>
    </div>
  );
}

type CourierFieldsProps = {
  courier: string;
  tracking: string;
  onCourier: (v: string) => void;
  onTracking: (v: string) => void;
  errors: Errors;
  disabled: boolean;
};

/** The courier and tracking number boxes, shared by Dispatch and Correct the tracking. */
export function CourierFields({ courier, tracking, onCourier, onTracking, errors, disabled }: CourierFieldsProps) {
  const id = useId();
  const delivery = useDelivery();
  const items = (delivery.data?.couriers ?? []).map((c) => ({ value: c.name, label: c.name }));
  return (
    <div className="grid gap-3 sm:grid-cols-2">
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-c`}>Courier</Label>
        <PxSelect id={`${id}-c`} label="Courier" value={courier} items={items} placeholder={delivery.isPending ? "Loading couriers" : "Choose a courier"} onChange={onCourier} disabled={disabled} invalid={!!errors.courier} describedBy={`${id}-cn`} className="h-11 sm:h-9" />
        <FieldNote id={`${id}-cn`} error={errors.courier} hint="From Sales, Delivery." />
      </div>
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-t`}>Tracking number</Label>
        <Input id={`${id}-t`} value={tracking} maxLength={40} autoComplete="off" spellCheck={false} disabled={disabled} aria-invalid={!!errors.tracking} aria-describedby={`${id}-tn`} onChange={(e) => onTracking(e.target.value)} className="h-11 font-mono sm:h-9" />
        <FieldNote id={`${id}-tn`} error={errors.tracking} hint="As the courier gave it." />
      </div>
    </div>
  );
}

function ShipStep({ order, allowed, onDone }: { order: OrderDetail; allowed: boolean; onDone: Done }) {
  const id = useId();
  const [courier, setCourier] = useState("");
  const [tracking, setTracking] = useState("");
  const [charge, setCharge] = useState<number | null>(null);
  const [errors, setErrors] = useState<Errors>({});
  const ship = useOrderStep<ShipBody>("ship");
  if (!allowed) return <Note>Packed. It waits to be dispatched.</Note>;
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    setErrors({});
    ship.mutate(
      { id: order.id, body: { courier, tracking, charge_paise: charge, version: order.version } },
      { onSuccess: () => onDone(`Dispatched with ${courier}. The shopper is emailed the tracking.`), onError: (err) => setErrors(errorsOf(err)) },
    );
  };
  const onCourier = (v: string) => {
    setCourier(v);
    setErrors((x) => ({ ...x, courier: "" }));
  };
  const onTracking = (v: string) => {
    setTracking(v);
    setErrors((x) => ({ ...x, tracking: "" }));
  };
  return (
    <form onSubmit={submit} className="grid gap-3">
      <CourierFields courier={courier} tracking={tracking} onCourier={onCourier} onTracking={onTracking} errors={errors} disabled={ship.isPending} />
      <div className="grid gap-1.5 sm:max-w-[50%]">
        <Label htmlFor={`${id}-p`}>What the courier charged</Label>
        <PriceInput id={`${id}-p`} value={charge} onChange={setCharge} disabled={ship.isPending} aria-describedby={`${id}-pn`} className="h-11 sm:h-9" />
        <FieldNote id={`${id}-pn`} error={errors.charge_paise} hint="Optional. Only the team sees it, for profit per order." />
      </div>
      {errors.form ? <Note tone="danger">{errors.form}</Note> : null}
      <Button type="submit" className={cn(BUTTON, "justify-self-start")} disabled={ship.isPending || !courier || !tracking.trim()}>
        {ship.isPending ? "Saving" : "Dispatch"}
      </Button>
    </form>
  );
}

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-wrap justify-between gap-x-4">
      <dt className="text-muted-foreground">{label}</dt>
      <dd>{children}</dd>
    </div>
  );
}

/** A parcel step in the team's words, the same steps the shopper sees. */
const PARCEL_STEP: Record<string, string> = {
  left_us: "Left us",
  on_the_road: "On the road",
  out_for_delivery: "Out for delivery",
  delivered: "Delivered",
  attention: "Needs attention",
};

/** Where the parcel is: the courier, the tracking number with its link, the courier's scans, and what it cost for
 * those who may see it. The shopper's own page is one tap away, so the team sees what the shopper sees. */
export function ParcelFacts({ order }: { order: OrderDetail }) {
  const { can } = useSession();
  // The courier's own page is for the people who handle parcels and money (TRACKING-PAGE-PLAN.md, every role).
  const courierPage = can("orders.fulfil") || can("invoices.view");
  const p = order.parcel;
  const shopperPage = order.track_key ? `${env.NEXT_PUBLIC_STORE_URL.replace(/\/$/, "")}/track/${order.number}?k=${encodeURIComponent(order.track_key)}` : "";
  return (
    <dl className="grid gap-1 text-sm">
      <Fact label="Courier">{order.courier}</Fact>
      <Fact label="Tracking number"><span className="font-mono">{order.tracking}</span></Fact>
      {order.shipped_at ? <Fact label="Left us">{formatDateIst(new Date(order.shipped_at))}</Fact> : null}
      {order.delivered_at ? <Fact label="Delivered">{formatDateIst(new Date(order.delivered_at))}</Fact> : null}
      {p ? (
        <>
          <Fact label="Where it is">
            <span className={cn(p.step === "attention" && "font-medium text-danger")}>{PARCEL_STEP[p.step] ?? "No step yet"}</span>
          </Fact>
          {p.expected_by && order.status === "shipped" ? <Fact label="Expected by">{formatDateIst(new Date(p.expected_by))}</Fact> : null}
          {p.last_tracked_at ? <Fact label="Last news">{formatStamp(p.last_tracked_at)}</Fact> : null}
        </>
      ) : order.status === "shipped" ? (
        <p className="text-xs text-muted-foreground">No scan from the courier yet. Steps appear here as the parcel moves.</p>
      ) : null}
      {order.charge_paise !== null ? <Fact label="Courier charged"><span className="tabular-nums">{formatPaise(order.charge_paise)}</span></Fact> : null}
      {p && p.events.length > 0 ? (
        <ol aria-label="The courier's scans" className="mt-2 grid gap-2 border-t border-border pt-2">
          {p.events.slice(0, 12).map((e) => (
            <li key={`${e.at}-${e.activity}`} className="grid gap-0.5">
              <span className="text-foreground">{e.activity || PARCEL_STEP[e.step] || "Scan"}</span>
              <span className="text-xs text-muted-foreground">{[e.city, formatStamp(e.at)].filter(Boolean).join(", ")}</span>
            </li>
          ))}
        </ol>
      ) : null}
      <div className="mt-1 flex flex-wrap gap-x-4">
        {shopperPage ? (
          <a href={shopperPage} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center gap-1.5 text-sm text-foreground underline underline-offset-4 sm:min-h-9">
            See it as the shopper does <ExternalLink aria-hidden strokeWidth={1.5} className="size-3.5" />
          </a>
        ) : null}
        {order.tracking_url && courierPage ? (
          <a href={order.tracking_url} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center gap-1.5 text-sm text-foreground underline underline-offset-4 sm:min-h-9">
            Courier&apos;s page <ExternalLink aria-hidden strokeWidth={1.5} className="size-3.5" />
          </a>
        ) : null}
      </div>
      {order.tracking_url && !courierPage ? <p className="text-xs text-muted-foreground">Only owners, admins, operations and finance open the courier&apos;s page.</p> : null}
      {order.tracking ? <p className="text-xs text-muted-foreground">Shoppers never see the courier: every email and store page leads them to their order on the store.</p> : null}
    </dl>
  );
}

function CorrectTracking({ order, onClose, onDone }: { order: OrderDetail; onClose: () => void; onDone: Done }) {
  const id = useId();
  const [courier, setCourier] = useState(order.courier);
  const [tracking, setTracking] = useState(order.tracking);
  const [reason, setReason] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const fix = useOrderStep<TrackingBody>("tracking");
  const submit = () => {
    setErrors({});
    fix.mutate(
      { id: order.id, body: { courier, tracking, reason, version: order.version } },
      {
        onSuccess: () => {
          onClose();
          onDone("Tracking corrected. The shopper is emailed the new number.");
        },
        onError: (err) => setErrors(errorsOf(err)),
      },
    );
  };
  return (
    <FormModal open onOpenChange={(v) => !v && onClose()} title="Correct the tracking" description="For a wrong courier or number while the parcel is on its way. The shopper is emailed the new one." submitLabel="Save" pending={fix.isPending} error={errors.form} onSubmit={submit}>
      <CourierFields courier={courier} tracking={tracking} onCourier={setCourier} onTracking={setTracking} errors={errors} disabled={fix.isPending} />
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-r`}>Why</Label>
        <Input id={`${id}-r`} value={reason} maxLength={300} disabled={fix.isPending} aria-invalid={!!errors.reason} aria-describedby={`${id}-rn`} onChange={(e) => setReason(e.target.value)} className="h-11 sm:h-9" />
        <FieldNote id={`${id}-rn`} error={errors.reason} hint="For example: typed the wrong number." />
      </div>
    </FormModal>
  );
}

function ShippedStep({ order, allowed, onDone }: { order: OrderDetail; allowed: boolean; onDone: Done }) {
  const id = useId();
  const [day, setDay] = useState(() => todayIst());
  const [errors, setErrors] = useState<Errors>({});
  const [fixing, setFixing] = useState(false);
  const deliver = useOrderStep<{ delivered_on: string; version: number }>("deliver");
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    setErrors({});
    deliver.mutate({ id: order.id, body: { delivered_on: day, version: order.version } }, { onSuccess: () => onDone("Marked delivered. The shopper is emailed."), onError: (err) => setErrors(errorsOf(err)) });
  };
  return (
    <div className="grid gap-4">
      <ParcelFacts order={order} />
      {/* Back with us (13b-3c): nothing to deliver until it is sent again. */}
      {allowed && !order.came_back ? (
        <>
          <form onSubmit={submit} className="flex flex-wrap items-end gap-3">
            <div className="grid gap-1.5">
              <Label htmlFor={`${id}-d`}>Day it arrived</Label>
              <DateField id={`${id}-d`} label="Day it arrived" value={day} max={todayIst()} disabled={deliver.isPending} invalid={!!errors.delivered_on} describedBy={`${id}-dn`} onChange={setDay} className="w-44" />
            </div>
            <Button type="submit" className={BUTTON} disabled={deliver.isPending || !day}>
              {deliver.isPending ? "Saving" : "Mark delivered"}
            </Button>
            <Button type="button" variant="ghost" className={BUTTON} disabled={deliver.isPending} onClick={() => setFixing(true)}>
              Correct the tracking
            </Button>
          </form>
          <FieldNote id={`${id}-dn`} error={errors.delivered_on || errors.form} hint="From the courier's tracking." />
          {fixing ? <CorrectTracking order={order} onClose={() => setFixing(false)} onDone={onDone} /> : null}
        </>
      ) : null}
    </div>
  );
}

// A returned order keeps its part for the box, the proof for a claim (13b-3b).
const SHOWN = new Set(["paid", "packed", "shipped", "delivered", "returned"]);

/** The Pack and dispatch part of an order. Everyone who sees orders sees where it is; only owners, admins and
 * operations act, and everyone else is told why. */
export function FulfilPart({ order, onDone }: { order: OrderDetail; onDone: Done }) {
  const { can } = useSession();
  // The box being typed lives here, above the step keyed by the order's version, so another person's note or change
  // never empties it (13b-3b).
  const [box, setBox] = useState<BoxDraft>(EMPTY_BOX);
  if (!SHOWN.has(order.status)) return null;
  const allowed = can("orders.fulfil");
  return (
    <section className="border-b border-border p-4 sm:p-5">
      <h3 className="mb-2 flex items-center gap-2 text-sm font-medium text-foreground">
        <TitleIcon icon={PackageCheck} />
        Pack and dispatch
      </h3>
      <div className="grid gap-3">
        {!allowed && order.status !== "delivered" && order.status !== "returned" ? <Note>Only owners, admins and operations pack and dispatch orders.</Note> : null}
        {order.status === "paid" || order.status === "packed" ? <HoldBar order={order} allowed={allowed} onDone={onDone} /> : null}
        {order.status === "paid" && !order.hold ? <PackStep key={order.version} order={order} allowed={allowed} onDone={onDone} box={box} setBox={setBox} /> : null}
        {/* A Shiprocket booking first, so a failed pickup or a booking to cancel is seen before anything else. */}
        <BookingFacts order={order} allowed={allowed} onDone={onDone} />
        {/* Book with Shiprocket (5a2) above dispatch by hand; a test order never goes to Shiprocket. */}
        {order.status === "packed" && !order.hold && allowed && !order.is_test ? <BookShiprocket key={`book-${order.version}`} order={order} onDone={onDone} /> : null}
        {order.status === "packed" && !order.hold ? <ShipStep key={order.version} order={order} allowed={allowed} onDone={onDone} /> : null}
        {order.status === "shipped" ? <ShippedStep key={order.version} order={order} allowed={allowed} onDone={onDone} /> : null}
        {order.status === "delivered" ? <ParcelFacts order={order} /> : null}
        {order.status !== "paid" ? <BoxLine order={order} allowed={allowed} onDone={onDone} /> : null}
      </div>
    </section>
  );
}
