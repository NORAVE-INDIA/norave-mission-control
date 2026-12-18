"use client";

import { BellRing, CalendarClock, PackageCheck } from "lucide-react";

import { ChoiceToggle, type ChoiceOption } from "@/components/shared/choice-toggle";
import { cn } from "@/lib/utils";

import { SELL_STATES, type SellState } from "../lib/sell-state";

const ICONS = { notify: BellRing, preorder: CalendarClock, ready: PackageCheck } as const;
const OPTIONS: ChoiceOption<SellState>[] = SELL_STATES.map((s) => ({ ...s, icon: ICONS[s.value] }));

type Props = { value: string; onChange: (next: SellState) => void; disabled?: boolean; /** One column, for a narrow panel. */ stacked?: boolean };

/** How a product is sold as three cards, each saying what the shopper then sees. Basics and the Sold as tile share it. */
export function SellStateChoice({ value, onChange, disabled, stacked = false }: Props) {
  return (
    <ChoiceToggle
      label="How it is sold"
      options={OPTIONS}
      value={(value in ICONS ? value : "notify") as SellState}
      onChange={onChange}
      disabled={disabled}
      className={cn("grid-cols-1", !stacked && "sm:grid-cols-3")}
      itemClassName="py-3"
    />
  );
}
