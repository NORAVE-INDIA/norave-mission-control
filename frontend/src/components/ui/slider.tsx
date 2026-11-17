"use client";

import { Slider as SliderPrimitive } from "@base-ui/react/slider";
import { cn } from "cn";

type SliderProps = SliderPrimitive.Root.Props<number> & {
  /** What the slider sets, read out by screen readers, for example "Model size". */
  label: string;
  /** The value in words, for example "90 percent". */
  valueText?: (value: number) => string;
};

/** A single value slider. Tokens only, both themes, a 44 px touch target round the thumb. */
function Slider({ className, label, valueText, ...props }: SliderProps) {
  return (
    <SliderPrimitive.Root data-slot="slider" className={cn("w-full touch-none select-none data-disabled:opacity-50", className)} {...props}>
      <SliderPrimitive.Control className="flex h-11 w-full cursor-pointer items-center data-disabled:cursor-not-allowed">
        <SliderPrimitive.Track className="relative h-1 w-full rounded-full bg-muted">
          <SliderPrimitive.Indicator className="rounded-full bg-primary" />
          <SliderPrimitive.Thumb
            getAriaLabel={() => label}
            getAriaValueText={valueText ? (_text, value) => valueText(value) : undefined}
            className="size-4.5 rounded-full border border-primary bg-background shadow-sm outline-none after:absolute after:-inset-3 focus-visible:ring-3 focus-visible:ring-ring/50" />
        </SliderPrimitive.Track>
      </SliderPrimitive.Control>
    </SliderPrimitive.Root>
  );
}

export { Slider };
