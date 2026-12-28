"use client";

import { Mars, Users, Venus } from "lucide-react";

import { ChoiceToggle, type ChoiceOption } from "./choice-toggle";
import type { Side } from "./side-tabs";

const OPTIONS: ChoiceOption<Side | "both">[] = [
  { value: "men", label: "Men", icon: Mars },
  { value: "women", label: "Women", icon: Venus },
  { value: "both", label: "Both", icon: Users },
];

type Props = { label: string; value: Side | "both"; onChange: (next: Side | "both") => void; disabled?: boolean; describedBy?: string };

/** The side of the store something shows on: Men, Women or both. */
export function WhichSide({ label, value, onChange, disabled, describedBy }: Props) {
  return <ChoiceToggle label={label} options={OPTIONS} value={value} disabled={disabled} describedBy={describedBy} onChange={onChange} className="grid-cols-3 sm:max-w-md" itemClassName="items-center justify-center px-2 sm:items-start sm:px-4" />;
}
