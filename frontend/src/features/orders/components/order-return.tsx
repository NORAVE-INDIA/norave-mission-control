"use client";

import { RotateCcw } from "lucide-react";
import Link from "next/link";
import { useId, useState } from "react";

import { FormModal } from "@/components/shared/form-modal";
import { TitleIcon } from "@/components/shared/title-icon";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { useSession } from "@/features/auth/components/session-provider";
import { NewsPart } from "@/features/news/components/news-bits";
import { apiUrl } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";
import { formatPaise } from "@/lib/money";

import { useAnswerReturn } from "../api/hooks";
import type { OrderDetail } from "../api/schemas";
import { type Done, type Errors, errorsOf } from "./order-parts";
import { ReturnCheckPart } from "./order-return-check";
import { ReturnPickupPart } from "./order-return-pickup";
import { ReturnSettlePart } from "./order-return-settle";

/** Returns and exchanges (5b2): what the shopper asked on a delivered order, and how the team answers it. */

const BUTTON = "h-11 px-4 sm:h-9";
/** The most letters a refusal's reason takes (the store's limit). */
const MAX_REASON = 500;
type Request = OrderDetail["returns"][number];
type Piece = Request["pieces"][number];

/** One piece and why, in a line: "Ranch Belt, M, Brown, 1 piece: damaged". */
export function pieceText(p: Pick<Piece, "name" | "size" | "colour" | "quantity" | "reason" | "new_size">): string {
  const what = [p.name, p.size, p.colour].filter(Boolean).join(", ");
  const count = p.quantity === 1 ? "1 piece" : `${p.quantity} pieces`;
  const why = p.reason === "damaged" ? "damaged" : p.reason === "wrong" ? "the wrong piece" : `wants size ${p.new_size || "another size"}`;
  return `${what}, ${count}: ${why}`;
}

/** What became of a settled piece (5b5), or "" before it is settled. */
export function outcomeText(p: Pick<Piece, "outcome" | "refund_paise" | "new_size">): string {
  switch (p.outcome) {
    case "refund":
      return `Refunded, ${formatPaise(p.refund_paise)}.`;
    case "new_size":
      return `Size ${p.new_size || "asked for"} sent.`;
    case "send_back":
      return "Sent back to the shopper.";
    default:
      return "";
  }
}

/** A settled request's refund, in words: "₹1,499 refunded", or where it is. */
function refundText(r: Request): string {
  const amount = formatPaise(r.refund_paise);
  if (r.refund === "processed") return `${amount} refunded`;
  if (r.refund === "failed") return `the refund of ${amount} did not go through`;
  return `the refund of ${amount} is on its way`;
}

/** Where a request stands, in a sentence for the team. */
export function returnStateText(r: Request): string {
  const by = r.decided_by ? ` by ${r.decided_by}` : "";
  const when = r.decided_at ? ` ${formatStamp(r.decided_at)}` : "";
  switch (r.state) {
    case "asked":
      return r.exchange ? "Waiting for an answer. The new size is held for the shopper until this is settled." : "Waiting for an answer.";
    case "approved":
      return `Approved${by}${when}. The pickup is next: the shopper sees it approved on their order page.`;
    case "refused":
      return `Not accepted${by}${when}${r.refuse_reason ? `: ${r.refuse_reason}` : "."}`;
    case "called_off":
      return "Called off by the shopper.";
    case "pickup_booked":
      return "The pickup is booked. The shopper can no longer call it off.";
    case "on_its_way":
      return "On its way back to us.";
    case "arrived":
      return r.pieces.some((p) => p.left > 0) ? "Back with us. Check each piece in: fine ones go back in stock." : "Back with us. Every piece is checked in.";
    case "refunded":
    case "exchanged":
    case "settled": {
      const bits = [r.refund_paise > 0 ? refundText(r) : "", r.exchange_number ? `its pieces go out on exchange order ${r.exchange_number}` : ""].filter(Boolean);
      const by = r.settled_by ? ` by ${r.settled_by}` : "";
      const when = r.closed_at ? ` ${formatStamp(r.closed_at)}` : "";
      return `Settled${by}${when}${bits.length > 0 ? `: ${bits.join(", and ")}.` : "."}${r.send_back_reason ? ` Sent back because: ${r.send_back_reason}` : ""}`;
    }
  }
}

/** A settled request's exchange order, linked: its pieces are packed and sent from there. */
function ExchangeLink({ request }: { request: Request }) {
  if (!request.exchange_order_id) return null;
  return (
    <Link href={`/orders?open=${encodeURIComponent(request.exchange_order_id)}`} className="w-fit text-sm text-foreground underline underline-offset-4">
      Open exchange order {request.exchange_number}
    </Link>
  );
}

function RefuseForm({ order, request, onClose, onDone }: { order: OrderDetail; request: Request; onClose: () => void; onDone: Done }) {
  const id = useId();
  const [reason, setReason] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const answer = useAnswerReturn();
  const submit = () => {
    setErrors({});
    if (!reason.trim()) {
      setErrors({ reason: "Say why, in words the shopper reads." });
      return;
    }
    answer.mutate(
      { id: order.id, number: request.number, body: { action: "refuse", reason } },
      {
        onSuccess: () => {
          onClose();
          onDone(`${request.number} is not accepted. The shopper is emailed your reason${request.exchange ? ", and the held size is back on sale" : ""}.`);
        },
        onError: (err) => setErrors(errorsOf(err)),
      },
    );
  };
  return (
    <FormModal
      open
      onOpenChange={(v) => !v && onClose()}
      title={`Refuse ${request.number}`}
      description={`The shopper reads your reason in an email and on their order page.${request.exchange ? " The size held for the exchange goes back on sale." : ""}`}
      submitLabel="Refuse the request"
      savingLabel="Saving"
      pending={answer.isPending}
      error={errors.form}
      onSubmit={submit}
    >
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-r`}>Why it is not accepted</Label>
        <Textarea
          id={`${id}-r`}
          value={reason}
          maxLength={MAX_REASON}
          disabled={answer.isPending}
          aria-invalid={!!errors.reason}
          aria-describedby={`${id}-rn`}
          onChange={(e) => setReason(e.target.value)}
        />
        <p id={`${id}-rn`} className={errors.reason ? "text-xs text-danger" : "text-xs text-muted-foreground"}>
          {errors.reason || "Calm and clear, for example: the photos show the piece has been worn, so it cannot be exchanged."}
        </p>
      </div>
    </FormModal>
  );
}

/** The shopper's photos of a request, each opening full size; for the people who see the shopper's details. */
function ReturnPhotos({ order, request }: { order: OrderDetail; request: Request }) {
  const { can } = useSession();
  if (request.photos === 0) return null;
  const word = request.photos === 1 ? "1 photo" : `${request.photos} photos`;
  if (!can("orders.view_contact")) return <p className="text-sm text-muted-foreground">{word} from the shopper. Only people who see the address see them.</p>;
  const base = `/v1/orders/${encodeURIComponent(order.id)}/returns/${encodeURIComponent(request.number)}/photos/`;
  return (
    <ul aria-label="The shopper's photos" className="flex flex-wrap gap-2">
      {Array.from({ length: request.photos }, (_, i) => i + 1).map((n) => (
        <li key={n}>
          <a href={apiUrl(base + n)} target="_blank" rel="noreferrer" className="block w-fit focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none">
            {/* eslint-disable-next-line @next/next/no-img-element -- a private picture from the API, never optimised */}
            <img src={apiUrl(base + n)} alt={`Photo ${n} of ${request.photos} from the shopper`} loading="lazy" className="h-24 w-24 border border-border object-cover" />
          </a>
        </li>
      ))}
    </ul>
  );
}

/**
 * The shopper's returns and exchanges on an order. The one in progress leads: when it was asked, each piece and why,
 * the photos and where it stands; the people who pack and send approve or refuse it. Everyone else is told who may.
 * Settled requests follow as a short history.
 */
export function ReturnPart({ order, onDone }: { order: OrderDetail; onDone: Done }) {
  const { can } = useSession();
  const [refusing, setRefusing] = useState(false);
  const [problem, setProblem] = useState("");
  const answer = useAnswerReturn();
  if (order.returns.length === 0) return null;
  const open = order.returns.find((r) => !r.closed_at);
  const past = order.returns.filter((r) => r.closed_at);
  const approve = (r: Request) => {
    setProblem("");
    answer.mutate(
      { id: order.id, number: r.number, body: { action: "approve" } },
      {
        onSuccess: () => onDone(`${r.number} is approved. The shopper sees it on their order page.`),
        onError: (err) => setProblem(errorsOf(err).form || "That did not go through. Try again."),
      },
    );
  };
  const title = open?.state === "asked" ? `The shopper asked to ${open.exchange ? "exchange" : "return"}` : "Returns and exchanges";
  return (
    <NewsPart row={order.id} part="return-request">
      <section aria-label="Returns and exchanges" className="border-b border-border p-4 sm:p-5">
        <h3 className="mb-2 flex items-center gap-2 text-sm font-medium text-foreground">
          <TitleIcon icon={RotateCcw} />
          {title}
        </h3>
        {open ? (
          <div className={open.state === "asked" ? "grid gap-3 border-l-2 border-danger pl-3" : "grid gap-3 border-l-2 border-border pl-3"}>
            <p className="text-sm text-foreground">
              {open.number}, asked {formatStamp(open.asked_at)}
            </p>
            <ul aria-label={`Pieces in ${open.number}`} className="grid gap-1 text-sm">
              {open.pieces.map((p, i) => (
                <li key={i}>{pieceText(p)}</li>
              ))}
            </ul>
            <ReturnPhotos order={order} request={open} />
            <p className="text-sm text-muted-foreground">{returnStateText(open)}</p>
            <ReturnPickupPart order={order} request={open} onDone={onDone} />
            <ReturnCheckPart order={order} request={open} onDone={onDone} />
            <ReturnSettlePart order={order} request={open} onDone={onDone} />
            {open.state === "asked" || open.state === "approved" ? (
              can("orders.fulfil") ? (
                <div className="flex flex-wrap gap-2">
                  {open.state === "asked" ? (
                    <Button type="button" className={BUTTON} disabled={answer.isPending} onClick={() => approve(open)}>
                      {answer.isPending ? "Approving" : "Approve"}
                    </Button>
                  ) : null}
                  <Button type="button" variant="outline" className={`${BUTTON} text-danger`} disabled={answer.isPending} onClick={() => setRefusing(true)}>
                    Refuse
                  </Button>
                </div>
              ) : open.state === "asked" ? (
                <p className="text-sm text-muted-foreground">Only owners, admins and operations answer a return or exchange.</p>
              ) : null
            ) : null}
            {problem ? (
              <p role="alert" className="text-sm text-danger">
                {problem}
              </p>
            ) : null}
          </div>
        ) : null}
        {past.length > 0 ? (
          <ul aria-label="Earlier returns and exchanges" className={open ? "mt-4 grid gap-3" : "grid gap-3"}>
            {past.map((r) => (
              <li key={r.number} className="grid gap-1 text-sm">
                <p className="text-foreground">
                  {r.number}, asked {formatStamp(r.asked_at)}
                </p>
                {r.pieces.map((p, i) => (
                  <p key={i} className="text-muted-foreground">
                    {pieceText(p)}
                    {p.outcome ? `. ${outcomeText(p)}` : ""}
                  </p>
                ))}
                <ReturnPhotos order={order} request={r} />
                <p className="text-muted-foreground">{returnStateText(r)}</p>
                <ExchangeLink request={r} />
                <ReturnCheckPart order={order} request={r} onDone={onDone} />
                <ReturnSettlePart order={order} request={r} onDone={onDone} />
              </li>
            ))}
          </ul>
        ) : null}
        {refusing && open ? <RefuseForm order={order} request={open} onClose={() => setRefusing(false)} onDone={onDone} /> : null}
      </section>
    </NewsPart>
  );
}
