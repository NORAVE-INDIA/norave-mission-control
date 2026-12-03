"use client";

import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { memo } from "react";

import { formatPaise } from "@/lib/money";
import { ease } from "@/lib/motion";
import { eanBars } from "@/lib/scan/ean-bars";
import { cn } from "@/lib/utils";

export type StickerShow = "full" | "code" | "bars";

type Props = {
  product: string;
  size: string;
  sku: string;
  code: string;
  mrpPaise: number | null;
  show: StickerShow;
  roll: boolean;
};

/**
 * A sticker as it will print (S17c), on white paper in both themes: the chosen layout, the real bars of the size's
 * code, and a long name shortened the way the printer shortens it. Changing the layout cross fades.
 */
export const StickerPreview = memo(function StickerPreview({ product, size, sku, code, mrpPaise, show, roll }: Props) {
  const reduce = useReducedMotion();
  return (
    <figure className="grid justify-items-center gap-2">
      <div
        aria-hidden
        className={cn(
          "relative w-64 overflow-hidden rounded-[3px] bg-label-paper text-label-ink shadow-[0_1px_0_var(--border),0_8px_24px_-12px_var(--overlay)]",
          roll ? "aspect-[2/1]" : "aspect-[38.1/21.2]",
        )}
      >
        <AnimatePresence mode="wait" initial={false}>
          <motion.div
            key={show}
            className="absolute inset-0 grid content-center px-2.5 py-1.5"
            initial={{ opacity: 0, scale: reduce ? 1 : 0.98 }}
            animate={{ opacity: 1, scale: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.18, ease }}
          >
            {show === "full" ? (
              <>
                <span className="mx-auto mb-0.5 size-1.5 rotate-45 bg-label-ink" />
                <span className="tracking-wordmark text-center font-display text-[7px] uppercase leading-none">NORAVÉ</span>
                <span className="mt-3 flex items-baseline justify-between gap-2 text-[9px] leading-tight">
                  <span className="truncate">{product}</span>
                  <span className="shrink-0 font-semibold">{mrpPaise ? `MRP ${formatPaise(mrpPaise)}` : "MRP"}</span>
                </span>
                <span className="flex items-baseline justify-between gap-2 text-[8px] leading-tight text-label-grey">
                  <span className="truncate">{size}</span>
                  <span className="shrink-0 text-[6px]">Incl. of all taxes</span>
                </span>
                <Bars code={code} className="mt-1.5 h-6" />
                <Digits code={code} className="text-[8px]" />
                <span className="truncate text-center text-[6px] tracking-[0.08em] text-label-grey">{sku}</span>
              </>
            ) : (
              <>
                <Bars code={code} className={show === "bars" ? "h-16" : "h-12"} />
                <Digits code={code} className="mt-0.5 text-[10px]" />
                {show === "code" ? <span className="truncate text-center text-[8px] tracking-[0.08em]">{sku}</span> : null}
              </>
            )}
          </motion.div>
        </AnimatePresence>
      </div>
      <figcaption className="text-xs text-muted-foreground">How each sticker prints</figcaption>
    </figure>
  );
});

/** The code's bars, with the white quiet zones either side that a scanner needs. */
function Bars({ code, className }: { code: string; className?: string }) {
  return (
    <svg viewBox="0 0 113 10" preserveAspectRatio="none" className={cn("w-full", className)}>
      {eanBars(code).map(([x, w]) => (
        <rect key={x} x={9 + x} y={0} width={w} height={10} className="fill-label-ink" />
      ))}
    </svg>
  );
}

/** The digits under the bars: the first, then two groups of six. */
function Digits({ code, className }: { code: string; className?: string }) {
  const grouped = code.length === 13 ? `${code[0]} ${code.slice(1, 7)} ${code.slice(7)}` : code;
  return <span className={cn("text-center tracking-[0.15em] tabular-nums", className)}>{grouped}</span>;
}
