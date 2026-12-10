"use client";

import { ChevronRight, ScanBarcode, Search } from "lucide-react";
import { useId, useRef, useState } from "react";

import { BarcodeScanner } from "@/components/shared/barcode-scanner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { errorMessage } from "@/lib/api/client";

import { findReturnPieces } from "../api/hooks";
import type { ReturnPieceMatch } from "../api/schemas";

/** The piece arrives (5b4), on Orders, Return requests: scan a returned piece's barcode (camera, a scanner gun or the
 * number typed) to find the request it belongs to. One match opens its order; several are listed, oldest first. */

const BUTTON = "h-11 px-4 sm:h-9";

export function ReturnScan({ onOpen }: { onOpen: (orderId: string) => void }) {
  const id = useId();
  const [code, setCode] = useState("");
  const [camera, setCamera] = useState(false);
  const [busy, setBusy] = useState(false);
  const [found, setFound] = useState<ReturnPieceMatch[] | null>(null);
  const [problem, setProblem] = useState("");
  // Only the latest look is shown: a slow answer to an earlier scan never replaces a newer one.
  const latest = useRef(0);
  const box = useRef<HTMLInputElement>(null);
  const look = async (raw: string) => {
    const value = raw.trim();
    setFound(null);
    if (!value) {
      setProblem("Scan the barcode, or type the number under the stripes.");
      return;
    }
    const mine = ++latest.current;
    setProblem("");
    setBusy(true);
    try {
      const { items } = await findReturnPieces(value);
      if (mine !== latest.current) return;
      setFound(items);
      if (items.length === 0) {
        setProblem("No return waiting to be checked in has this piece.");
        // Kept to correct a typo, and chosen whole so a scanner gun's next read replaces it.
        box.current?.select();
        return;
      }
      setCode(""); // a scanner gun types here: the next piece must not be added to this number
      if (items.length === 1) onOpen(items[0].order_id);
    } catch (err) {
      if (mine === latest.current) setProblem(errorMessage(err));
    } finally {
      if (mine === latest.current) setBusy(false);
    }
  };
  return (
    <section aria-label="Scan a returned piece" className="mb-4 grid gap-2 border border-border p-3 sm:p-4">
      <form
        className="flex flex-wrap items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          void look(code);
        }}
      >
        <div className="grid min-w-0 flex-1 basis-56 gap-1.5">
          <Label htmlFor={`${id}-c`}>Barcode of the returned piece</Label>
          <Input ref={box} id={`${id}-c`} value={code} inputMode="numeric" autoComplete="off" aria-describedby={`${id}-s`} onChange={(e) => setCode(e.target.value)} className="h-11 sm:h-9" />
        </div>
        <Button type="submit" className={BUTTON} disabled={busy}>
          <Search aria-hidden />
          {busy ? "Finding" : "Find"}
        </Button>
        <Button type="button" variant="outline" className={BUTTON} onClick={() => setCamera(true)}>
          <ScanBarcode aria-hidden strokeWidth={1.5} />
          Scan with the camera
        </Button>
      </form>
      <p id={`${id}-s`} role="status" aria-live="polite" className={problem ? "text-sm text-danger" : "text-sm text-muted-foreground"}>
        {problem || (found && found.length > 1 ? `${found.length} returns wait for this piece. Open the one in your hand.` : "Find the request a returned piece belongs to, then check it in on its order.")}
      </p>
      {found && found.length > 1 ? (
        <ul aria-label="Returns waiting for this piece" className="grid gap-1">
          {found.map((m) => (
            <li key={m.line}>
              <Button type="button" variant="ghost" className="h-auto min-h-11 w-full justify-start px-2 py-2 text-left whitespace-normal sm:min-h-9" onClick={() => onOpen(m.order_id)}>
                <span className="grid">
                  <span className="text-sm text-foreground">
                    {m.order_number}, return {m.number}
                  </span>
                  <span className="text-xs text-muted-foreground">
                    {[m.name, m.size, m.colour].filter(Boolean).join(", ")}, {m.left} to check
                  </span>
                </span>
                <ChevronRight aria-hidden className="ml-auto shrink-0" />
              </Button>
            </li>
          ))}
        </ul>
      ) : null}
      <BarcodeScanner
        open={camera}
        title="Scan a returned piece"
        description="Hold the tag's barcode in the frame."
        onClose={() => setCamera(false)}
        onRead={(read) => {
          setCamera(false);
          setCode(read);
          void look(read);
        }}
      />
    </section>
  );
}
