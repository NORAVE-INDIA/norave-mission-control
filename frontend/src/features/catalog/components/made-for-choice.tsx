"use client";

import { Mars, Users, Venus } from "lucide-react";

import { ChoiceToggle, type ChoiceOption } from "@/components/shared/choice-toggle";

import { MADE_FOR, type MadeFor } from "../lib/made-for";

const ICONS = { men: Mars, women: Venus, everyone: Users } as const;
const OPTIONS: ChoiceOption<MadeFor>[] = MADE_FOR.map((m) => ({ ...m, icon: ICONS[m.value] }));

type Props = { value: string; onChange: (next: MadeFor) => void; disabled?: boolean; describedBy?: string };

/** Who a product is for (R4), which Google Shopping asks of every piece. */
export function MadeForChoice({ value, onChange, disabled, describedBy }: Props) {
  return (
    <ChoiceToggle
      label="Made for"
      options={OPTIONS}
      value={(value in ICONS ? value : "men") as MadeFor}
      onChange={onChange}
      disabled={disabled}
      describedBy={describedBy}
      className="grid-cols-[auto_auto_auto] sm:grid-cols-3" // on a phone each choice is as wide as its word needs
      itemClassName="items-center justify-center px-2 sm:items-start sm:px-4"
    />
  );
}
