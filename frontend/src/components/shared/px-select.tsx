"use client";

// Pixel Select by lumesec (21st.dev), rebuilt on the Base UI select so it is
// placed on screen, works in dialogs and forms, and reads the NORAVE tokens.

import { Select } from "@base-ui/react/select";
import { ChevronDown } from "lucide-react";
import { useRef, useState } from "react";

import { PixelHighlight } from "@/components/shared/dropdown/pixel-highlight";
import { RollText } from "@/components/shared/dropdown/roll-text";
import { dropdownRow, dropdownSurface } from "@/components/shared/dropdown/surface";
import { renderUnfold } from "@/components/shared/dropdown/unfold";
import { cn } from "@/lib/utils";

export type SelectOption = {
  value: string;
  label: string;
  /** A quiet second line in the menu. */
  description?: string;
};

/** An empty value ("") cannot be picked in the underlying list, so it travels under this key. */
const EMPTY_KEY = "__empty";

type PxSelectProps = {
  id?: string;
  value: string;
  onChange: (value: string) => void;
  /** Include { value: "", label: "Not set" } to let the person clear the choice. */
  items: readonly SelectOption[];
  placeholder?: string;
  disabled?: boolean;
  invalid?: boolean;
  describedBy?: string;
  /** Names the control when there is no visible label tied to `id`. */
  label?: string;
  /** Sends the value with a plain form submit. */
  name?: string;
  /** Classes for the button, for width and height. */
  className?: string;
  /** Classes for the menu, for a minimum width. */
  contentClassName?: string;
};

/**
 * The one dropdown for "pick one of these", in the store and in Mission Control.
 * The menu unfolds from the button, a pixel highlight springs between rows, the
 * chosen row carries a pixel check and the label rolls when it changes.
 * Never a native select.
 */
export function PxSelect({ id, value, onChange, items, placeholder, disabled, invalid, describedBy, label, name, className, contentClassName }: PxSelectProps) {
  const listRef = useRef<HTMLDivElement>(null);
  const keyed = items.map((i) => ({ ...i, value: i.value === "" ? EMPTY_KEY : i.value }));
  const hasEmpty = items.some((i) => i.value === "");
  const current = value === "" ? (hasEmpty ? EMPTY_KEY : null) : value;
  const index = keyed.findIndex((i) => i.value === current);
  const selected = index >= 0 ? keyed[index] : null;
  // the label rolls only when the person picks; other changes swap it in place
  const [roll, setRoll] = useState({ index, direction: 1, animate: false });

  return (
    <Select.Root
      value={current}
      items={keyed}
      name={name}
      disabled={disabled}
      onValueChange={(v) => {
        if (v === null || v === undefined) return;
        const next = keyed.findIndex((i) => i.value === v);
        setRoll({ index: next, direction: next >= index ? 1 : -1, animate: true });
        onChange(v === EMPTY_KEY ? "" : String(v));
      }}
    >
      <Select.Trigger
        id={id}
        aria-label={label}
        aria-invalid={invalid || undefined}
        aria-describedby={describedBy}
        className={cn(
          "group flex h-11 w-full min-w-0 items-center gap-2 rounded-lg border border-input bg-transparent pr-2.5 pl-3 text-left text-base outline-none select-none sm:h-9 sm:text-sm",
          "transition-colors duration-(--duration-fast) ease-(--ease-soft) hover:border-border-strong",
          "focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 data-popup-open:border-ring",
          "disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive aria-invalid:ring-3 aria-invalid:ring-destructive/20",
          className,
        )}
      >
        <span className="min-w-0 flex-1 overflow-x-clip">
          {selected ? (
            <RollText text={selected.label} direction={roll.direction} animate={roll.animate && roll.index === index} />
          ) : (
            <span className="block truncate text-muted-foreground">{placeholder ?? "Choose"}</span>
          )}
        </span>
        <ChevronDown
          aria-hidden
          strokeWidth={1.5}
          className="size-4 shrink-0 text-muted-foreground transition-transform duration-(--duration-base) ease-(--ease-soft) group-data-popup-open:rotate-180"
        />
      </Select.Trigger>
      <Select.Portal>
        <Select.Positioner alignItemWithTrigger={false} side="bottom" align="start" sideOffset={6} collisionPadding={12} className="isolate z-50 outline-none">
          <Select.Popup render={renderUnfold} className={cn(dropdownSurface, "relative w-(--anchor-width) min-w-40 p-1", contentClassName)}>
            <PixelHighlight scrollerRef={listRef} showCheck />
            <Select.List ref={listRef} className="relative max-h-[min(15rem,calc(var(--available-height)-0.5rem))] overflow-y-auto overscroll-contain outline-none">
              {keyed.map((i) => (
                <Select.Item key={i.value} value={i.value} className={cn(dropdownRow, "grid gap-px pr-9")}>
                  <Select.ItemText className="truncate">{i.label}</Select.ItemText>
                  {i.description ? <small className="text-xs text-muted-foreground">{i.description}</small> : null}
                </Select.Item>
              ))}
            </Select.List>
          </Select.Popup>
        </Select.Positioner>
      </Select.Portal>
    </Select.Root>
  );
}
