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

import { type StockCount, useCountStock, useReceiveStock } from "../api/variant-hooks";
import { lookupBarcode } from "../lib/find-barcode";
import { addNone, addPiece, cannotCount, MAX_COUNTED, setCount, totalPieces, type Counted } from "../lib/stock-in";

type Props = {
  open: boolean;
  onClose: () => void;
  onDone: (said: string) => void;
  /** in adds the pieces to stock; count compares them with Mission Control's stock, then sets each size (Phase 3). */
  mode?: "in" | "count";
};

/**
 * Stock in by scanning (S17): the camera stays open and each piece scanned adds one to its size. A handheld scanner can
 * type into the box instead. Counts can be corrected; nothing changes stock until Save, which adds every size in one
 * go as a restock, with its audit sentence.
 */
export function StockInDialog({ open, onClose, onDone, mode = "in" }: Props) {
  const save = useReceiveStock();
  const tally = useCountStock();
  // The comparison, once Compare is pressed in a stock count; scanning goes on after Back to counting.
  const [compared, setCompared] = useState<StockCount | null>(null);
  const counting = mode === "count";
  const busy = save.isPending || tally.isPending;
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
    if (compared) {
      setSaid({ text: "Go back to counting to scan more pieces.", bad: true });
      return;
    }
    if (busy) return;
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
      const next = addPiece(listRef.current, b, counting ? MAX_COUNTED : undefined);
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
    setCompared(null);
    key.current = crypto.randomUUID();
    onClose();
  };
  const close = () => {
    if (busy) return;
    if (list.length > 0 && !leaving) {
      setLeaving(true);
      return;
    }
    reset();
  };
  const items = () => list.map((c) => ({ variant_id: c.variantId, counted: c.count }));
  const onCompare = () => {
    setSaid(null);
    // Each comparison is a new save: a count corrected after a lost answer is never taken for the old one.
    key.current = crypto.randomUUID();
    tally.mutate({ key: key.current, apply: false, items: items() }, { onSuccess: setCompared, onError: (e) => setSaid({ text: errorMessage(e), bad: true }) });
  };
  const countNone = (o: StockCount["not_scanned"][number]) => {
    const next = addNone(listRef.current, { variantId: o.variant_id, productId: "", product: o.product_name, size: o.size, sku: o.sku });
    listRef.current = next;
    setList(next);
    setCompared(null);
    setSaid({ text: `${o.product_name}, ${o.size}: counted as none. Compare again.`, bad: false });
  };
  const onApply = () => {
    // The stock the comparison showed goes along, so a sale or delivery since is never overwritten blind.
    const shown = new Map(compared?.rows.map((r) => [r.variant_id, r.on_hand]));
    tally.mutate(
      { key: key.current, apply: true, items: items().map((it) => ({ ...it, on_hand: shown.get(it.variant_id) })) },
      {
        onSuccess: (r) => {
          reset();
          onDone(r.applied === 0 ? "The count matched Mission Control. Nothing changed." : `Stock count saved: ${r.applied} ${r.applied === 1 ? "size" : "sizes"} changed.`);
        },
        onError: (e) => setSaid({ text: errorMessage(e), bad: true }),
      },
    );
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
      reading={!busy && !compared}
      title={counting ? "Stock count" : "Stock in"}
      description={
        counting
          ? "Scan every piece on the shelf. Only the sizes you scan are counted; nothing changes until you apply."
          : "Scan each piece as it comes in. Nothing changes stock until you save."
      }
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
        {compared ? (
          <CountCompare rows={compared.rows} notScanned={compared.not_scanned} onNone={countNone} disabled={busy} />
        ) : list.length > 0 ? (
          <ul className="grid max-h-56 divide-y divide-border overflow-y-auto border border-border">
            {list.map((c) => (
              <CountRow
                key={c.variantId}
                item={c}
                disabled={busy}
                onChange={(n) => {
                  listRef.current = setCount(listRef.current, c.variantId, n, counting, counting ? MAX_COUNTED : undefined);
                  setList(listRef.current);
                }}
              />
            ))}
          </ul>
        ) : null}
        {leaving ? (
          <p role="alert" className="text-sm text-danger">
            {counting
              ? "This count is not applied yet. Close again to leave without applying it."
              : `${total} ${total === 1 ? "piece is" : "pieces are"} not added to stock yet. Close again to leave without adding them.`}
          </p>
        ) : null}
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="flex items-baseline gap-1.5 text-sm text-foreground">
            <RollingNumber value={total} className="font-display text-2xl" />
            {total === 1 ? "piece" : "pieces"}
          </p>
          {!counting ? (
            <Button type="button" className="h-11 px-4 sm:h-9" disabled={total === 0 || busy} onClick={onSave}>
              {save.isPending ? "Saving" : "Add to stock"}
            </Button>
          ) : compared ? (
            <span className="flex flex-wrap gap-2">
              <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" disabled={busy} onClick={() => setCompared(null)}>
                Back to counting
              </Button>
              <Button type="button" className="h-11 px-4 sm:h-9" disabled={busy || compared.rows.some((r) => r.problem && r.change !== 0)} onClick={onApply}>
                {tally.isPending ? "Saving" : changesLabel(compared.rows)}
              </Button>
            </span>
          ) : (
            <Button type="button" className="h-11 px-4 sm:h-9" disabled={total === 0 || busy} onClick={onCompare}>
              {tally.isPending ? "Comparing" : "Compare with stock"}
            </Button>
          )}
        </div>
      </div>
    </BarcodeScanner>
  );
}

function changesLabel(rows: StockCount["rows"]): string {
  const n = rows.filter((r) => r.change !== 0).length;
  return n === 0 ? "Finish, nothing to change" : `Apply ${n} ${n === 1 ? "change" : "changes"}`;
}

type CompareProps = { rows: StockCount["rows"]; notScanned: StockCount["not_scanned"]; onNone: (o: StockCount["not_scanned"][number]) => void; disabled: boolean };

/**
 * The count beside Mission Control's stock: what changes and why a size cannot take its count, then the sizes of the
 * same products that hold stock but were not scanned, each with Count as none.
 */
function CountCompare({ rows, notScanned, onNone, disabled }: CompareProps) {
  return (
    <div className="grid gap-2">
    <ul aria-label="The count beside Mission Control's stock" className="grid max-h-56 divide-y divide-border overflow-y-auto border border-border">
      {rows.map((r) => (
        <li key={r.variant_id} className="grid gap-0.5 px-3 py-2">
          <span className="flex items-baseline justify-between gap-3">
            <span className="text-sm break-words text-foreground">{`${r.product_name}, ${r.size}`}</span>
            <span className={cn("shrink-0 text-sm tabular-nums", r.change === 0 ? "text-muted-foreground" : "text-foreground")}>
              {r.change === 0 ? "Matches" : `${r.on_hand} to ${r.counted} (${r.change > 0 ? "+" : ""}${r.change})`}
            </span>
          </span>
          {r.problem ? <span className="text-xs text-danger">{r.problem}</span> : null}
        </li>
      ))}
    </ul>
    {notScanned.length > 0 ? (
      <ul aria-label="Not scanned" className="grid max-h-40 divide-y divide-border overflow-y-auto border border-border">
        {notScanned.map((o) => (
          <li key={o.variant_id} className="flex items-center justify-between gap-3 px-3 py-2">
            <span className="grid min-w-0">
              <span className="text-sm break-words text-foreground">{`${o.product_name}, ${o.size}`}</span>
              <span className="text-xs text-muted-foreground">{`Not scanned. Mission Control has ${o.on_hand}.`}</span>
            </span>
            <Button type="button" variant="outline" className="h-11 shrink-0 px-3 sm:h-9" disabled={disabled} onClick={() => onNone(o)}>
              Count as none
            </Button>
          </li>
        ))}
      </ul>
    ) : null}
    </div>
  );
}

type RowProps = { item: Counted; disabled: boolean; onChange: (n: number) => void };

/** One size counted so far, with its count to correct. */
const CountRow = memo(function CountRow({ item, disabled, onChange }: RowProps) {
  const name = `${item.product}, ${item.size}`;
  return (
    <li className="flex items-center justify-between gap-3 px-3 py-2">
      <span className="grid min-w-0">
        <span className="text-sm break-words text-foreground">{name}</span>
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
