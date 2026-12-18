"use client";

import { Camera, Footprints, MessageCircleQuestion, PackageCheck, PackageX, ScanLine, Tag, TriangleAlert, X } from "lucide-react";
import { useId, useRef, useState } from "react";

import { ChoiceToggle, type ChoiceOption } from "@/components/shared/choice-toggle";
import { FormModal } from "@/components/shared/form-modal";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useSession } from "@/features/auth/components/session-provider";
import { useRequestKey } from "@/features/catalog/lib/request-key";
import { apiUrl } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";

import { useCheckReturnPiece } from "../api/hooks";
import type { OrderDetail } from "../api/schemas";
import { shrinkPhoto } from "./order-box";
import { type Done, type Errors, errorsOf, FieldNote } from "./order-parts";

/** The piece arrives (5b4): each returned piece is checked in with the piece in hand. Fine goes back in stock; not fine
 * stays out with why, a note and a photo. A check is never changed after: a mistake is put right with Adjust stock. */

const BUTTON = "h-11 px-4 sm:h-9";
type Request = OrderDetail["returns"][number];
type Piece = Request["pieces"][number];
type Check = Piece["checks"][number];
type Outcome = "fine" | "not_fine";

/** The steps of a request whose pieces may be checked in. */
const COMING_BACK = new Set<Request["state"]>(["approved", "pickup_booked", "on_its_way", "arrived"]);

const WHYS: ChoiceOption<string>[] = [
  { value: "worn", label: "Worn", icon: Footprints },
  { value: "tags_off", label: "Tags taken off", icon: Tag },
  { value: "damaged", label: "Damaged", icon: TriangleAlert },
  { value: "other", label: "Something else", icon: MessageCircleQuestion },
];
const whyWord = (why: string) => WHYS.find((w) => w.value === why)?.label.toLowerCase() ?? "not fine";
const pieces = (n: number) => (n === 1 ? "1 piece" : `${n} pieces`);
const pieceName = (p: Piece) => [p.name, p.size, p.colour].filter(Boolean).join(", ");

/** One check in a line: "1 piece back in stock, by Harman 10 Dec 2026, 2:00 PM". */
export function checkText(c: Check): string {
  const when = `${c.by || "the team"} ${formatStamp(c.at)}`;
  if (c.fine) return `${pieces(c.quantity)} back in stock, by ${when}`;
  return `${pieces(c.quantity)} kept out of stock: ${whyWord(c.why)}.${c.note ? ` ${c.note}${/[.!?]$/.test(c.note) ? "" : "."}` : ""} By ${when}`;
}

function CheckForm({ order, request, piece, onClose, onDone }: { order: OrderDetail; request: Request; piece: Piece; onClose: () => void; onDone: Done }) {
  const id = useId();
  const input = useRef<HTMLInputElement>(null);
  // The same check sent again keeps its key, so a second tap or a retry counts nothing twice; a changed one gets a new key.
  const keyFor = useRequestKey();
  const [outcome, setOutcome] = useState<Outcome>("fine");
  const [quantity, setQuantity] = useState(piece.left);
  const [why, setWhy] = useState("");
  const [note, setNote] = useState("");
  const [photo, setPhoto] = useState<Blob | null>(null);
  const [errors, setErrors] = useState<Errors>({});
  const save = useCheckReturnPiece();
  const busy = save.isPending;
  const choose = async (file: File | undefined) => {
    if (!file) return;
    setErrors((e) => ({ ...e, file: "" }));
    try {
      setPhoto(await shrinkPhoto(file));
    } catch (err) {
      setErrors((e) => ({ ...e, file: err instanceof Error ? err.message : "That photo could not be read." }));
    }
  };
  const submit = () => {
    setErrors({});
    const fine = outcome === "fine";
    if (!fine && !why) {
      setErrors({ why: "Choose what is wrong with it." });
      return;
    }
    if (!fine && why === "other" && note.trim().length < 3) {
      setErrors({ note: "Say what is wrong, in a few words." });
      return;
    }
    const sent = { line: piece.line, outcome, quantity, why: fine ? "" : why, note: fine ? "" : note.trim() };
    const shot = fine ? undefined : (photo ?? undefined);
    const key = keyFor({ ...sent, photo: shot ? `${shot.size}:${shot.type}` : "" });
    save.mutate(
      { id: order.id, number: request.number, body: { ...sent, key }, photo: shot },
      {
        onSuccess: () => {
          onClose();
          onDone(fine ? `${pieces(quantity)} of ${piece.name} ${quantity === 1 ? "is" : "are"} back in stock.` : `${pieces(quantity)} of ${piece.name} kept out of stock: ${whyWord(why)}.`);
        },
        onError: (err) => setErrors(errorsOf(err)),
      },
    );
  };
  return (
    <FormModal
      open
      onOpenChange={(v) => !v && onClose()}
      title={`Check ${pieceName(piece)}`}
      description="Fine pieces go back in stock. A check is not changed after, so put a mistake right with Adjust stock on the product."
      submitLabel="Save the check"
      savingLabel="Saving"
      pending={busy}
      error={errors.form}
      onSubmit={submit}
    >
      <ChoiceToggle
        label="How the piece came back"
        value={outcome}
        onChange={setOutcome}
        disabled={busy}
        options={[
          { value: "fine", label: "Fine", description: "Back in stock", icon: PackageCheck },
          { value: "not_fine", label: "Not fine", description: "Kept out of stock", icon: PackageX },
        ]}
      />
      {piece.left > 1 ? (
        <div className="grid gap-1.5">
          <Label htmlFor={`${id}-q`}>How many</Label>
          <PxSelect
            id={`${id}-q`}
            label="How many"
            value={String(quantity)}
            items={Array.from({ length: piece.left }, (_, i) => ({ value: String(i + 1), label: pieces(i + 1) }))}
            onChange={(v) => setQuantity(Number(v))}
            disabled={busy}
            invalid={!!errors.quantity}
            describedBy={`${id}-qn`}
            className="h-11 sm:h-9"
          />
          <FieldNote id={`${id}-qn`} error={errors.quantity} hint={`${pieces(piece.left)} still to check.`} />
        </div>
      ) : null}
      {outcome === "not_fine" ? (
        <>
          <div className="grid gap-1.5">
            <span aria-hidden className="text-sm leading-none font-medium">What is wrong</span>
            <ChoiceToggle label="What is wrong" options={WHYS} value={why} onChange={(v) => {
                setWhy(v);
                setErrors((e) => ({ ...e, why: "" }));
              }}
              disabled={busy} describedBy={`${id}-wn`} />
            <FieldNote id={`${id}-wn`} error={errors.why} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor={`${id}-n`}>Note</Label>
            <Input id={`${id}-n`} value={note} maxLength={300} disabled={busy} aria-invalid={!!errors.note} aria-describedby={`${id}-nn`} onChange={(e) => {
                setNote(e.target.value);
                setErrors((x) => ({ ...x, note: "" }));
              }} className="h-11 sm:h-9" />
            <FieldNote id={`${id}-nn`} error={errors.note} hint={why === "other" ? "Say what is wrong." : "Optional, for the team."} />
          </div>
          <div className="grid gap-1.5">
            <input
              ref={input}
              type="file"
              accept="image/*"
              capture="environment"
              className="sr-only"
              tabIndex={-1}
              aria-label="Photo of the piece"
              onChange={(e) => {
                const file = e.target.files?.[0];
                e.target.value = ""; // so the same photo can be chosen again
                void choose(file);
              }}
            />
            <div className="flex flex-wrap items-center gap-2">
              <Button type="button" variant="outline" className={BUTTON} disabled={busy} aria-describedby={`${id}-pn`} onClick={() => input.current?.click()}>
                <Camera aria-hidden />
                {photo ? "Take it again" : "Add a photo"}
              </Button>
              {photo ? (
                <Button type="button" variant="ghost" className={BUTTON} disabled={busy} onClick={() => setPhoto(null)}>
                  <X aria-hidden />
                  Remove the photo
                </Button>
              ) : null}
            </div>
            <FieldNote id={`${id}-pn`} error={errors.file} hint={photo ? "Photo added." : "Optional, proof of what came back."} />
          </div>
        </>
      ) : null}
    </FormModal>
  );
}

/** The checks of one piece, and its photo for the people who see the shopper's details (it may show the label). */
function Checks({ order, piece }: { order: OrderDetail; piece: Piece }) {
  const { can } = useSession();
  if (piece.checks.length === 0) return null;
  const see = can("orders.view_contact");
  return (
    <ul aria-label={`Checks of ${pieceName(piece)}`} className="grid gap-1.5">
      {piece.checks.map((c) => {
        const src = apiUrl(`/v1/orders/${encodeURIComponent(order.id)}/return-checks/${encodeURIComponent(c.id)}/photo`);
        return (
          <li key={c.id} className="grid gap-1.5 text-sm text-muted-foreground">
            <p>{checkText(c)}</p>
            {c.photo && see ? (
              <a href={src} target="_blank" rel="noreferrer" className="block w-fit focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none">
                {/* eslint-disable-next-line @next/next/no-img-element -- a private picture from the API, never optimised */}
                <img src={src} alt={`The piece as it came back: ${whyWord(c.why)}`} loading="lazy" className="h-24 w-24 border border-border object-cover" />
              </a>
            ) : c.photo ? (
              <p className="text-xs">Only people who see the address see the photo.</p>
            ) : null}
          </li>
        );
      })}
    </ul>
  );
}

/** Each piece of a request coming back: how many are still to check, the checks made, and Check for the people who
 * pack and send. Everyone else is told who may. Nothing before the request is approved. */
export function ReturnCheckPart({ order, request, onDone }: { order: OrderDetail; request: Request; onDone: Done }) {
  const { can } = useSession();
  const [checking, setChecking] = useState<Piece | null>(null);
  const open = COMING_BACK.has(request.state);
  if (!open && !request.pieces.some((p) => p.checks.length > 0)) return null;
  const allowed = can("orders.fulfil");
  const waiting = open && request.pieces.some((p) => p.left > 0);
  return (
    <div className="grid gap-3">
      {request.pieces.map((p) => (
        <div key={p.line || pieceName(p)} className="grid gap-1.5">
          {request.pieces.length > 1 && (p.checks.length > 0 || (open && p.left > 0)) ? <p className="text-sm text-foreground">{pieceName(p)}</p> : null}
          <Checks order={order} piece={p} />
          {open && p.left > 0 ? (
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
              <p className="text-sm text-muted-foreground">{p.left === p.quantity ? `${p.left} to check in.` : `${p.left} more to check in.`}</p>
              {allowed ? (
                <Button type="button" variant="outline" className={BUTTON} aria-label={`Check this piece, ${pieceName(p)}`} onClick={() => setChecking(p)}>
                  <ScanLine aria-hidden />
                  Check this piece
                </Button>
              ) : null}
            </div>
          ) : null}
        </div>
      ))}
      {waiting && !allowed ? <p className="text-sm text-muted-foreground">Only owners, admins and operations check a returned piece.</p> : null}
      {checking ? <CheckForm order={order} request={request} piece={checking} onClose={() => setChecking(null)} onDone={onDone} /> : null}
    </div>
  );
}
