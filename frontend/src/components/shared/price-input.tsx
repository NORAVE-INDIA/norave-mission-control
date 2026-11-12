"use client";

import { useId, useState } from "react";

import { Input } from "@/components/ui/input";
import { formatPaise, paiseToInput, parseRupees } from "@/lib/money";
import { cn } from "@/lib/utils";

type PriceInputProps = Omit<React.ComponentProps<"input">, "value" | "onChange" | "type"> & {
  /** The price in paise, or null when empty or not a price yet. */
  value: number | null;
  onChange: (paise: number | null) => void;
};

/**
 * A rupees box that turns what is typed into paise. It refuses more than two decimals
 * and shows the price back the way it will appear, for example Rs 1,299.50.
 */
export function PriceInput({ value, onChange, className, id, disabled, "aria-describedby": describedBy, ...rest }: PriceInputProps) {
  const own = useId();
  const [text, setText] = useState(paiseToInput(value));
  const [seen, setSeen] = useState(value);
  // The value was changed from outside (reset, discard), so show it. Our own typing never lands here.
  if (seen !== value) {
    setSeen(value);
    if (value !== parseRupees(text)) setText(paiseToInput(value));
  }
  const parsed = parseRupees(text);
  const bad = text.trim() !== "" && parsed === null;
  const noteId = `${id ?? own}-price-note`;

  return (
    <div className="flex flex-col gap-1">
      <div className="relative">
        <span aria-hidden className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-sm text-muted-foreground">
          Rs
        </span>
        <Input
          {...rest}
          id={id}
          inputMode="decimal"
          autoComplete="off"
          disabled={disabled}
          value={text}
          aria-invalid={bad || rest["aria-invalid"] || undefined}
          aria-describedby={[describedBy, noteId].filter(Boolean).join(" ")}
          onChange={(e) => {
            setText(e.target.value);
            onChange(parseRupees(e.target.value));
          }}
          className={cn("h-11 pl-9 text-base tabular-nums sm:h-9 sm:text-sm", className)}
        />
      </div>
      <p id={noteId} role={bad ? "alert" : undefined} className={cn("min-h-4 text-xs tabular-nums", bad ? "text-danger" : "text-muted-foreground")}>
        {bad ? "Use rupees with at most two decimals, like 1299.50." : parsed !== null ? formatPaise(parsed) : ""}
      </p>
    </div>
  );
}
