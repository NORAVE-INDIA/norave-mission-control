"use client";

import { Popover } from "@base-ui/react/popover";
import { X } from "lucide-react";
import { AnimatePresence, domAnimation, LazyMotion } from "motion/react";
import { useRef } from "react";

import { cn } from "@/lib/utils";

import { ExpandingPopup, overButton } from "./dropdown/expanding-popup";
import { dropdownSurface } from "./dropdown/surface";

type QuickEditProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The tile or chip that opens it; it keeps its own look and gets the popup's aria. */
  trigger: React.ReactElement<Record<string, unknown>>;
  title: string;
  description?: string;
  children: React.ReactNode;
};

/**
 * A small edit that opens right where its tile or chip is: it grows out of the button and folds back into it,
 * holds one small form, and closes with Esc, a tap outside or its close button. The page around it stays in view.
 */
export function QuickEdit({ open, onOpenChange, trigger, title, description, children }: QuickEditProps) {
  const triggerRef = useRef<HTMLButtonElement>(null);
  return (
    <Popover.Root open={open} onOpenChange={onOpenChange}>
      <Popover.Trigger ref={triggerRef} render={trigger} />
      {/* The popup's motion parts are the light kind, which animate only inside LazyMotion. */}
      <LazyMotion features={domAnimation}>
        <AnimatePresence>
          {open ? (
            <Popover.Portal keepMounted>
              <Popover.Positioner side="bottom" align="start" sideOffset={overButton} collisionPadding={16} className="z-50">
                <ExpandingPopup triggerRef={triggerRef} className={cn(dropdownSurface, "w-[min(24rem,calc(100vw-2rem))] overflow-hidden p-0")}>
                  <header className="flex items-start justify-between gap-2 border-b border-border py-3 pr-1 pl-4">
                    <div className="min-w-0">
                      <Popover.Title className="font-display text-lg leading-snug text-foreground">{title}</Popover.Title>
                      {description ? <Popover.Description className="text-xs text-muted-foreground">{description}</Popover.Description> : null}
                    </div>
                    <Popover.Close aria-label="Close" className="-mt-1 flex size-11 shrink-0 items-center justify-center text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring">
                      <X aria-hidden strokeWidth={1.5} className="size-4" />
                    </Popover.Close>
                  </header>
                  {/* Never taller than the room the positioner found (less the header), so it never runs off the screen. */}
                  <div className="max-h-[min(28rem,calc(100dvh-10rem),calc(var(--available-height)-6rem))] overflow-y-auto overscroll-contain p-4">{children}</div>
                </ExpandingPopup>
              </Popover.Positioner>
            </Popover.Portal>
          ) : null}
        </AnimatePresence>
      </LazyMotion>
    </Popover.Root>
  );
}
