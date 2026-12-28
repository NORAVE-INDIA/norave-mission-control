"use client";

import { ShoppingBag } from "lucide-react";

import { Switch } from "@/components/ui/switch";

/** Whether the store's bag shows the code by itself (owner, 27 Dec 2026): a shopper never has to hear of a code to use it. */
export function OfferedSwitch({ on, onChange, disabled }: { on: boolean; onChange: (on: boolean) => void; disabled?: boolean }) {
  return (
    <label className="flex min-h-14 items-center gap-3 border border-border px-3 py-2.5">
      <ShoppingBag aria-hidden strokeWidth={1.5} className="size-4 shrink-0 text-muted-foreground" />
      <span className="grid min-w-0 flex-1 gap-0.5">
        <span className="text-sm text-foreground">Show it in the bag</span>
        <span className="text-xs leading-snug text-muted-foreground">
          {on ? "The store shows the code to every shopper who can use it. They put it on with one tap." : "Only people you give the code to know about it."}
        </span>
      </span>
      <Switch aria-label="Show it in the bag" checked={on} disabled={disabled} onCheckedChange={onChange} />
    </label>
  );
}
