"use client";

import { Minus, Plus } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { memo, useRef, useState } from "react";

import { BarcodeScanner } from "@/components/shared/barcode-scanner";
import { RollingNumber } from "@/components/shared/rolling-number";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";
import { readBarcode } from "@/lib/barcode";
import { ease } from "@/lib/motion";
import { cn } from "@/lib/utils";

import { useReceiveStock } from "../api/variant-hooks";
import { lookupBarcode } from "../lib/find-barcode";
import { addPiece, cannotCount, setCount, totalPieces, type Counted } from "../lib/stock-in";

type Props = { open: boolean; onClose: () => void; onDone: (said: string) => void };

/**
 * Stock in by scanning (S17): the camera stays open and each piece scanned adds one to its size. A handheld scanner can
 * type into the box instead. Counts can be corrected; nothing changes stock until Save, which adds every size in one
 * go as a restock, with its audit sentence.
 */
export function StockInDialog({ open, onClose, onDone }: Props) {
  const save = useReceiveStock();
  const reduce = useReducedMotion();
  const [list, setList] = useState<Counted[]>([]);
  const [said, setSaid] = useState<{ text: string; bad: boolean } | null>(null);
  const [typed, setTyped] = useState("");
  // Closing with pieces not yet added asks once first, so a stray tap never loses a long count.
  const [leaving, setLeaving] = useState(false);
  // Every scan gets its own number, so the same sentence for the same size is still announced each time.
  const [scans, setScans] = useState(0);
  // One key for one count, so a retried save adds nothing twice; a new count gets a new one. The server refuses the
  // same key with a changed number, so a count whose answer was lost is never guessed.
  const key = useRef(crypto.randomUUID());
  // Each opening is a session; a lookup that answers after the dialog closed belongs to an old one and is ignored.
  const session = useRef(0);
  // The list as it is now, for scans that answer one after another before the screen catches up.
  const listRef = useRef<Counted[]>([]);
  const total = totalPieces(list);

  const count = async (raw: string) => {
    if (save.isPending) return;
    const mine = session.current;
    const { code } = readBarcode(raw);
    if (!code) {
      setSaid({ text: "That is not a barcode Mission Control reads. Check the number on the label.", bad: true });
      return;
    }
    try {
      const b = await lookupBarcode(code);
      if (mine !== session.current) return;
      const why = cannotCount(b);
      if (why) {
        setSaid({ text: why, bad: true });
        return;
      }
      const next = addPiece(listRef.current, b);
      listRef.current = next;
      setList(next);
      setScans((n) => n + 1);
      const now = next.find((c) => c.variantId === b.variant_id)?.count ?? 1;
      setSaid({ text: `${b.product_name}, ${[b.size, b.colour].filter(Boolean).join(" ") || "one size"}: ${now} counted`, bad: false });
      setLeaving(false);
      navigator.vibrate?.(40);
    } catch (e) {
      if (mine !== session.current) return;
      const missing = e instanceof ApiError && e.status === 404;
      setSaid({ text: missing ? "This barcode is not in Mission Control. Give it to a size first." : errorMessage(e), bad: true });
    }
  };
  // Starts a new count: a new key and session, nothing counted.
  const reset = () => {
    session.current++;
    listRef.current = [];
    setList([]);
    setSaid(null);
    setLeaving(false);
    key.current = crypto.randomUUID();
    onClose();
  };
  const close = () => {
    if (save.isPending) return;
    if (list.length > 0 && !leaving) {
      setLeaving(true);
      return;
    }
    reset();
  };
  const onSave = () => {
    save.mutate(
      { key: key.current, items: list.map((c) => ({ variant_id: c.variantId, quantity: c.count })) },
      {
        onSuccess: (r) => {
          const sizes = list.length;
          reset();
          onDone(`Added ${r.pieces} ${r.pieces === 1 ? "piece" : "pieces"} to stock across ${sizes} ${sizes === 1 ? "size" : "sizes"}.`);
        },
        onError: (e) => setSaid({ text: errorMessage(e), bad: true }),
      },
    );
  };

  return (
    <BarcodeScanner
      open={open}
      onClose={close}
      onRead={(code) => void count(code)}
      reading={!save.isPending}
      title="Stock in"
      description="Scan each piece as it comes in. Nothing changes stock until you save."
    >
      <div className="grid gap-3 border-t border-border pt-3">
        <form
          className="flex gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (typed.trim()) void count(typed);
            setTyped("");
          }}
        >
          <Input
            value={typed}
            disabled={save.isPending}
            inputMode="numeric"
            aria-label="Type a barcode, or use a handheld scanner"
            placeholder="Type a barcode, or use a handheld scanner"
            className="h-11 sm:h-9"
            onChange={(e) => setTyped(e.target.value)}
          />
          <Button type="submit" variant="outline" className="h-11 px-3 sm:h-9" disabled={!typed.trim()}>
            Add
          </Button>
        </form>
        <AnimatePresence initial={false} mode="popLayout">
          {said ? (
            <motion.p
              key={scans + said.text}
              role="status"
              aria-live="polite"
              className={cn("text-sm", said.bad ? "text-danger" : "text-foreground")}
              initial={{ opacity: 0, y: reduce ? 0 : 4 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0 }}
              transition={{ duration: 0.16, ease }}
            >
              {said.text}
            </motion.p>
          ) : null}
        </AnimatePresence>
        {list.length > 0 ? (
          <ul className="grid max-h-56 divide-y divide-border overflow-y-auto border border-border">
            {list.map((c) => (
              <CountRow
                key={c.variantId}
                item={c}
                disabled={save.isPending}
                onChange={(n) => {
                  listRef.current = setCount(listRef.current, c.variantId, n);
                  setList(listRef.current);
                }}
              />
            ))}
          </ul>
        ) : null}
        {leaving ? (
          <p role="alert" className="text-sm text-danger">
            {total} {total === 1 ? "piece is" : "pieces are"} not added to stock yet. Close again to leave without adding them.
          </p>
        ) : null}
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="flex items-baseline gap-1.5 text-sm text-foreground">
            <RollingNumber value={total} className="font-display text-2xl" />
            {total === 1 ? "piece" : "pieces"}
          </p>
          <Button type="button" className="h-11 px-4 sm:h-9" disabled={total === 0 || save.isPending} onClick={onSave}>
            {save.isPending ? "Saving" : "Add to stock"}
          </Button>
        </div>
      </div>
    </BarcodeScanner>
  );
}

type RowProps = { item: Counted; disabled: boolean; onChange: (n: number) => void };

/** One size counted so far, with its count to correct. */
const CountRow = memo(function CountRow({ item, disabled, onChange }: RowProps) {
  const name = `${item.product}, ${item.size}`;
  return (
    <li className="flex items-center justify-between gap-3 px-3 py-2">
      <span className="grid min-w-0">
        <span className="truncate text-sm text-foreground">{name}</span>
        <span className="truncate font-mono text-xs text-muted-foreground">{item.sku}</span>
      </span>
      <span className="flex items-center gap-1">
        <Button type="button" variant="outline" size="icon" className="size-11 sm:size-9" aria-label={`One less ${name}`} disabled={disabled} onClick={() => onChange(item.count - 1)}>
          <Minus aria-hidden strokeWidth={1.5} />
        </Button>
        <span className="w-8 text-center text-sm tabular-nums text-foreground" aria-label={`${item.count} counted`}>
          {item.count}
        </span>
        <Button type="button" variant="outline" size="icon" className="size-11 sm:size-9" aria-label={`One more ${name}`} disabled={disabled} onClick={() => onChange(item.count + 1)}>
          <Plus aria-hidden strokeWidth={1.5} />
        </Button>
      </span>
    </li>
  );
});
