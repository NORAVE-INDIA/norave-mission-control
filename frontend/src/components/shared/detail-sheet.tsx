"use client";

import { X } from "lucide-react";

import { Sheet, SheetClose, SheetContent, SheetDescription, SheetTitle } from "@/components/ui/sheet";

type DetailSheetProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  /** Buttons pinned to the bottom, always in reach of a thumb. */
  footer?: React.ReactNode;
  children: React.ReactNode;
};

/**
 * Details of one item. Full screen on phones, a panel on the right from tablet up.
 * The body scrolls, the title and the footer stay where they are.
 */
export function DetailSheet({ open, onOpenChange, title, description, footer, children }: DetailSheetProps) {
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side="right"
        showCloseButton={false}
        className="gap-0 p-0 data-[side=right]:w-full data-[side=right]:sm:max-w-lg data-[side=right]:xl:max-w-xl"
      >
        <header className="flex items-start justify-between gap-2 border-b border-border py-3 pr-2 pl-4 sm:pl-5">
          <div className="flex min-w-0 flex-col gap-0.5">
            <SheetTitle className="font-display text-lg leading-snug">{title}</SheetTitle>
            {description ? <SheetDescription className="truncate">{description}</SheetDescription> : null}
          </div>
          <SheetClose
            aria-label="Close"
            className="-mt-1 flex size-11 shrink-0 items-center justify-center text-muted-foreground transition-colors hover:text-foreground focus-visible:text-foreground"
          >
            <X aria-hidden strokeWidth={1.5} className="size-4" />
          </SheetClose>
        </header>
        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain">{children}</div>
        {footer ? <footer className="flex flex-wrap items-center gap-2 border-t border-border bg-background p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] sm:px-5">{footer}</footer> : null}
      </SheetContent>
    </Sheet>
  );
}
