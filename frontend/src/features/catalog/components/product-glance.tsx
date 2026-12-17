"use client";

import { ChevronLeft, ChevronRight, Store, type LucideIcon } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion, type HTMLMotionProps } from "motion/react";
import { memo, useState } from "react";

import { RollText } from "@/components/shared/dropdown/roll-text";
import { QuickEdit } from "@/components/shared/quick-edit";
import { Reveal } from "@/components/shared/reveal";
import { RollingNumber } from "@/components/shared/rolling-number";
import { StockBadge } from "@/components/shared/stock-badge";
import { TitleIcon } from "@/components/shared/title-icon";
import { Button } from "@/components/ui/button";
import { useBatches } from "@/features/batches/api/hooks";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { duration, ease, easeInOut } from "@/lib/motion";
import { formatPaiseRange } from "@/lib/money";
import { cn } from "@/lib/utils";

import type { Product, Variant } from "../api/schemas";
import { SECTIONS, type SectionId } from "../lib/readiness";
import { sellStateLabel, type SellState } from "../lib/sell-state";
import { jumpToSection } from "../lib/use-active-section";
import { PriceDialog } from "./price-dialog";
import { SECTION_ICONS } from "./section-nav";
import { SellStateChoice } from "./sell-state-choice";
import { StockAdjuster } from "./stock-adjuster";
import { variantName } from "./variant-row";

const SOLD_HINT: Record<string, string> = { notify: "Shoppers ask to be told", preorder: "Reserved from a batch", ready: "Can be bought now" };
const TILE =
  "flex min-w-0 flex-col gap-2 bg-background p-4 text-left outline-none transition-colors duration-150 hover:bg-surface focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset active:bg-muted data-popup-open:bg-surface";

type Face = { label: string; icon: LucideIcon; value: React.ReactNode; hint: string; alert?: boolean; /** What a tap does, read out. */ does: string };

type TileProps = { face: Face; index: number } & HTMLMotionProps<"button">;

/** One tile. It is also the quick edit's button, so the popup's props (aria, ref, click) arrive through `rest`. */
function Tile({ face, index, className, ...rest }: TileProps) {
  const reduce = useReducedMotion();
  return (
    <motion.button
      type="button"
      {...rest}
      initial={reduce ? false : { opacity: 0, y: 8 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: duration.menu, ease, delay: reduce ? 0 : index * 0.05 }}
      className={cn(TILE, className)}
    >
      <span className="flex items-center justify-between gap-2">
        <span className="tracking-label text-[0.65rem] uppercase text-muted-foreground">{face.label}</span>
        <TitleIcon icon={face.icon} />
      </span>
      {/* Words roll to the new value, in and out, like the selects; numbers already roll on their own. */}
      <span className="font-display text-xl leading-tight text-foreground tabular-nums sm:text-2xl">{typeof face.value === "string" ? <RollText text={face.value} direction={1} animate /> : face.value}</span>
      <span className={cn("truncate text-xs transition-colors duration-150", face.alert ? "text-danger" : "text-muted-foreground")}>
        <RollText text={face.hint} direction={1} animate />
      </span>
      <span className="sr-only">{face.does}</span>
    </motion.button>
  );
}

/** The sizes with what can be sold; tapping one opens its stock change right here. */
/** The size list and one size's adjuster slide between each other: forward to a size, back to the list. */
function StockPanel(props: { product: Product; variants: Variant[]; onDone: (message: string) => void }) {
  const [open, setOpen] = useState<string | null>(null);
  const reduce = useReducedMotion();
  const chosen = props.variants.find((v) => v.id === open);
  const dir = chosen ? 1 : -1;
  return (
    <AnimatePresence mode="wait" initial={false} custom={dir}>
      <motion.div
        key={chosen?.id ?? "list"}
        custom={dir}
        variants={{ in: (d: number) => ({ opacity: 0, x: reduce ? 0 : 16 * d }), rest: { opacity: 1, x: 0 }, out: (d: number) => ({ opacity: 0, x: reduce ? 0 : -16 * d, transition: { duration: duration.fast * 0.7, ease: easeInOut } }) }}
        initial="in"
        animate="rest"
        exit="out"
        transition={{ duration: duration.fast, ease }}
      >
        <StockBody {...props} chosen={chosen} setOpen={setOpen} />
      </motion.div>
    </AnimatePresence>
  );
}

function StockBody({ product, variants, onDone, chosen, setOpen }: { product: Product; variants: Variant[]; onDone: (message: string) => void; chosen: Variant | undefined; setOpen: (id: string | null) => void }) {
  if (chosen) {
    return (
      <div className="-m-4">
        <div className="flex items-center justify-between gap-2 border-b border-border py-1 pr-4 pl-1">
          <button type="button" onClick={() => setOpen(null)} className="inline-flex min-h-11 items-center gap-1 px-3 text-xs text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring">
            <ChevronLeft aria-hidden strokeWidth={1.5} className="size-4" />
            All sizes
          </button>
          <p className="truncate text-sm font-medium text-foreground">{variantName(chosen)}</p>
        </div>
        <StockAdjuster productId={product.id} variant={chosen} onClose={() => setOpen(null)} onDone={onDone} />
      </div>
    );
  }
  return (
    <ul aria-label="Stock by size" className="-mx-4 -my-2 divide-y divide-border">
      {variants.map((v) => (
        <li key={v.id}>
          <button
            type="button"
            onClick={() => setOpen(v.id)}
            className="flex min-h-14 w-full items-center gap-3 px-4 py-2 text-left outline-none transition-colors duration-150 hover:bg-surface focus-visible:bg-surface focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
          >
            <span className="grid min-w-0 flex-1">
              <span className="truncate text-sm text-foreground">{variantName(v)}</span>
              <span className="text-xs text-muted-foreground tabular-nums">
                {v.stock_on_hand} on hand, {v.available} available
              </span>
            </span>
            <StockBadge state={v.stock_state} />
            <ChevronRight aria-hidden strokeWidth={1.5} className="size-4 shrink-0 text-muted-foreground" />
          </button>
        </li>
      ))}
    </ul>
  );
}

/** A pre-order with no open batch can only take details, so the panel says so and points to Batches. */
function NoOpenBatch({ productId, show, onGo }: { productId: string; show: boolean; onGo: () => void }) {
  const { data } = useBatches(productId, 1, 100); // the same list the Batches section reads, so no second request
  return (
    <Reveal show={show && !!data && !data.items.some((b) => b.state === "open")}>
      <div className="mt-3 grid gap-2 border border-border bg-surface px-3 py-2.5 text-xs text-foreground">
        <p>No batch is open, so shoppers can only leave their details for the next one.</p>
        <Button type="button" variant="outline" className="h-11 justify-self-start px-3 sm:h-9" onClick={onGo}>
          Go to Batches
        </Button>
      </div>
    </Reveal>
  );
}

type Props = {
  product: Product;
  /** May set prices on this product (price.change, and the product can be edited). */
  canPrice?: boolean;
  /** May change stock (stock.adjust). */
  canStock?: boolean;
  /** The Sold as value on the page right now (it may not be saved yet), and how to change it. Without it the tile goes to Basics. */
  sellState?: string;
  onSellState?: (next: SellState) => void;
};

/**
 * The product in four facts under its name: price, what can be sold, its variants and how it is sold. Each tile
 * changes its fact right there when the person may: Price opens Set price, Available the stock of each size, Sold
 * as the three choices. Otherwise, and for Variants, it goes to its section, where the reason is shown.
 */
export const ProductGlance = memo(function ProductGlance({ product, canPrice = false, canStock = false, sellState, onSellState }: Props) {
  const [quick, setQuick] = useState<"stock" | "sold" | null>(null);
  const [pricing, setPricing] = useState(false);
  const [notice, showNotice] = useTransientMessage(6000);
  const active = product.variants.filter((v) => v.status === "active");
  const prices = active.flatMap((v) => (v.price ? [v.price.price_paise] : []));
  const unpriced = active.length - prices.length;
  const sum = (pick: (v: Variant) => number) => active.reduce((n, v) => n + pick(v), 0);
  const low = active.filter((v) => v.stock_state === "low").length;
  const out = active.filter((v) => v.stock_state === "none").length;
  const short = [low ? `${low} low` : "", out ? `${out} out of stock` : ""].filter(Boolean).join(", ");
  const sold = sellState ?? product.sell_state;
  const go = (section: SectionId) => `Go to ${SECTIONS.find((s) => s.id === section)?.label}`;
  const priceOn = canPrice && active.length > 0;
  const stockOn = canStock && !product.deleted_at && active.length > 0;
  const toggle = (which: "stock" | "sold") => (next: boolean) => setQuick(next ? which : null);

  const price: Face = {
    label: "Price",
    icon: SECTION_ICONS.prices,
    value: prices.length ? formatPaiseRange(Math.min(...prices), Math.max(...prices)) : "No price yet",
    hint: prices.length === 0 ? "Set one in Prices" : unpriced ? `${unpriced} without a price` : active.some((v) => v.price?.kind === "sale") ? "On sale now" : "Includes GST",
    does: priceOn ? "Set price" : go("prices"),
  };
  const stock: Face = {
    label: "Available",
    icon: SECTION_ICONS.stock,
    value: <RollingNumber value={sum((v) => v.available)} />,
    hint: active.length === 0 ? "No variants yet" : short || `${sum((v) => v.stock_on_hand)} on hand, ${sum((v) => v.reserved)} in carts`,
    alert: short !== "",
    does: stockOn ? "Change stock" : go("stock"),
  };
  const variants: Face = { label: "Variants", icon: SECTION_ICONS.variants, value: active.length, hint: active.length ? active.map(variantName).join(", ") : "Add sizes or colours", does: go("variants") };
  const sellFace: Face = {
    label: "Sold as",
    icon: Store,
    value: sellStateLabel(sold),
    hint: sold !== product.sell_state ? "Not saved yet" : (SOLD_HINT[sold] ?? SOLD_HINT.notify),
    alert: sold !== product.sell_state,
    does: onSellState ? "Change how it is sold" : go("basics"),
  };

  return (
    <div className="grid gap-2">
      <div role="group" aria-label="At a glance" className="grid grid-cols-2 gap-px border border-border bg-border lg:grid-cols-4">
        <Tile face={price} index={0} onClick={() => (priceOn ? setPricing(true) : jumpToSection("prices"))} />
        {stockOn ? (
          <QuickEdit open={quick === "stock"} onOpenChange={toggle("stock")} title="Stock" description="Tap a size to change how many you have. It counts at once." trigger={<Tile face={stock} index={1} />}>
            <StockPanel
              product={product}
              variants={active}
              onDone={(m) => {
                setQuick(null);
                showNotice(m);
              }}
            />
          </QuickEdit>
        ) : (
          <Tile face={stock} index={1} onClick={() => jumpToSection("stock")} />
        )}
        <Tile face={variants} index={2} onClick={() => jumpToSection("variants")} />
        {onSellState ? (
          <QuickEdit open={quick === "sold"} onOpenChange={toggle("sold")} title="How it is sold" description="Save at the bottom of the page to keep the change." trigger={<Tile face={sellFace} index={3} />}>
            <SellStateChoice value={sold} onChange={onSellState} stacked />
            <NoOpenBatch
              productId={product.id}
              show={sold === "preorder"}
              onGo={() => {
                setQuick(null);
                jumpToSection("batches");
              }}
            />
          </QuickEdit>
        ) : (
          <Tile face={sellFace} index={3} onClick={() => jumpToSection("basics")} />
        )}
      </div>
      <p role="status" aria-live="polite" className="sr-only">
        {notice}
      </p>
      <Reveal show={!!notice}>
        <p aria-hidden className="border border-border bg-surface px-4 py-3 text-sm text-foreground">
          {notice}
        </p>
      </Reveal>
      <PriceDialog product={product} kind={pricing ? "regular" : null} onClose={() => setPricing(false)} onDone={showNotice} />
    </div>
  );
});
