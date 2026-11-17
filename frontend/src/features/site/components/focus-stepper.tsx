"use client";

import { Minus, Plus } from "lucide-react";
import { useId } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

import { clampPct, step } from "../lib/focus";

type Props = { label: string; value: number; disabled?: boolean; onChange: (n: number) => void };

/** A number from 0 to 100 with buttons for steps of 5. Works with a keyboard and without a pointer. */
export function FocusStepper({ label, value, disabled, onChange }: Props) {
  const id = useId();
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id} className="text-sm">
        {label}
      </Label>
      <div className="flex items-center gap-1">
        <Button type="button" variant="outline" size="icon" aria-label={`${label} down by 5`} disabled={disabled || value <= 0} onClick={() => onChange(step(value, -1))} className="size-11 sm:size-9">
          <Minus aria-hidden strokeWidth={1.5} />
        </Button>
        <Input
          id={id}
          type="number"
          inputMode="numeric"
          min={0}
          max={100}
          step={1}
          value={value}
          disabled={disabled}
          onChange={(e) => {
            const n = e.target.valueAsNumber;
            if (!Number.isNaN(n)) onChange(clampPct(n));
          }}
          className="h-11 w-20 text-center text-base tabular-nums sm:h-9 sm:text-sm"
        />
        <Button type="button" variant="outline" size="icon" aria-label={`${label} up by 5`} disabled={disabled || value >= 100} onClick={() => onChange(step(value, 1))} className="size-11 sm:size-9">
          <Plus aria-hidden strokeWidth={1.5} />
        </Button>
      </div>
    </div>
  );
}
