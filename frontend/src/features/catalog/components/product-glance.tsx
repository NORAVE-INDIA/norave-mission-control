"use client";

import { Store, type LucideIcon } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import { memo } from "react";

import { RollingNumber } from "@/components/shared/rolling-number";
import { TitleIcon } from "@/components/shared/title-icon";
import { duration, ease } from "@/lib/motion";
import { formatPaiseRange } from "@/lib/money";
import { cn } from "@/lib/utils";

import type { Product } from "../api/schemas";
import { SECTIONS, type SectionId } from "../lib/readiness";
import { sellStateLabel } from "../lib/sell-state";
import { jumpToSection } from "../lib/use-active-section";
import { SECTION_ICONS } from "./section-nav";
import { variantName } from "./variant-row";

const SOLD_HINT: Record<string, string> = { notify: "Shoppers ask to be told", preorder: "Reserved from a batch", ready: "Can be bought now" };

type Tile = { section: SectionId; label: string; icon: LucideIcon; value: React.ReactNode; hint: string; alert?: boolean };

/** The product in four facts under its name: price, what can be sold, its variants and how it is sold. Each one goes to its section. */
export const ProductGlance = memo(function ProductGlance({ product }: { product: Product }) {
  const reduce = useReducedMotion();
  const active = product.variants.filter((v) => v.status === "active");
  const prices = active.flatMap((v) => (v.price ? [v.price.price_paise] : []));
  const unpriced = active.length - prices.length;
  const sum = (pick: (v: (typeof active)[number]) => number) => active.reduce((n, v) => n + pick(v), 0);
  const low = active.filter((v) => v.stock_state === "low").length;
  const out = active.filter((v) => v.stock_state === "none").length;
  const short = [low ? `${low} low` : "", out ? `${out} out of stock` : ""].filter(Boolean).join(", ");
  const tiles: Tile[] = [
    {
      section: "prices",
      label: "Price",
      icon: SECTION_ICONS.prices,
      value: prices.length ? formatPaiseRange(Math.min(...prices), Math.max(...prices)) : "No price yet",
      hint: prices.length === 0 ? "Set one in Prices" : unpriced ? `${unpriced} without a price` : active.some((v) => v.price?.kind === "sale") ? "On sale now" : "Includes GST",
    },
    {
      section: "stock",
      label: "Available",
      icon: SECTION_ICONS.stock,
      value: <RollingNumber value={sum((v) => v.available)} />,
      hint: active.length === 0 ? "No variants yet" : short || `${sum((v) => v.stock_on_hand)} on hand, ${sum((v) => v.reserved)} in carts`,
      alert: short !== "",
    },
    {
      section: "variants",
      label: "Variants",
      icon: SECTION_ICONS.variants,
      value: active.length,
      hint: active.length ? active.map(variantName).join(", ") : "Add sizes or colours",
    },
    { section: "basics", label: "Sold as", icon: Store, value: sellStateLabel(product.sell_state), hint: SOLD_HINT[product.sell_state] ?? SOLD_HINT.notify },
  ];
  return (
    <div role="group" aria-label="At a glance" className="grid grid-cols-2 gap-px border border-border bg-border lg:grid-cols-4">
      {tiles.map((t, i) => (
        <motion.button
          key={t.label}
          type="button"
          onClick={() => jumpToSection(t.section)}
          initial={reduce ? false : { opacity: 0, y: 8 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: duration.menu, ease, delay: reduce ? 0 : i * 0.05 }}
          className="flex min-w-0 flex-col gap-2 bg-background p-4 text-left outline-none transition-colors duration-150 hover:bg-surface focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset active:bg-muted"
        >
          <span className="flex items-center justify-between gap-2">
            <span className="tracking-label text-[0.65rem] uppercase text-muted-foreground">{t.label}</span>
            <TitleIcon icon={t.icon} />
          </span>
          <span className="font-display text-xl leading-tight text-foreground tabular-nums sm:text-2xl">{t.value}</span>
          <span className={cn("truncate text-xs", t.alert ? "text-danger" : "text-muted-foreground")}>{t.hint}</span>
          <span className="sr-only">Go to {SECTIONS.find((s) => s.id === t.section)?.label}</span>
        </motion.button>
      ))}
    </div>
  );
});
