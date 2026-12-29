"use client";

import { Mars, Users, Venus } from "lucide-react";

import { ChoiceToggle, type ChoiceOption } from "@/components/shared/choice-toggle";

import { MADE_FOR, type MadeFor } from "../lib/made-for";

const ICONS = { men: Mars, women: Venus, everyone: Users } as const;
const EXPLAINED: ChoiceOption<MadeFor>[] = MADE_FOR.map((m) => ({ ...m, icon: ICONS[m.value] }));
const OPTIONS = EXPLAINED.map((o) => ({ ...o, description: undefined }));

type Props = {
  /** Empty while nobody has chosen yet, so no choice is on. */
  value: string;
  onChange: (next: MadeFor) => void;
  disabled?: boolean;
  describedBy?: string;
  /** One under the other, each saying what follows from it. */
  explain?: boolean;
};

/** Who a product is for (R4), which Google Shopping asks of every piece. */
export function MadeForChoice({ value, onChange, disabled, describedBy, explain = false }: Props) {
  return (
    <ChoiceToggle
      label="Made for"
      options={explain ? EXPLAINED : OPTIONS}
      value={value as MadeFor}
      onChange={onChange}
      disabled={disabled}
      describedBy={describedBy}
      className={explain ? "grid-cols-1" : "grid-cols-[auto_auto_auto] sm:grid-cols-3"} // on a phone each choice is as wide as its word needs
      itemClassName={explain ? "py-3" : "items-center justify-center px-2 sm:items-start sm:px-4"}
    />
  );
}
