"use client";

import { Popover } from "@base-ui/react/popover";
import { ArrowUpRight, Maximize2, X } from "lucide-react";
import { AnimatePresence, domAnimation, LazyMotion } from "motion/react";
import Link from "next/link";
import { useRef, useState } from "react";

import { ExpandingPopup, overButton } from "@/components/shared/dropdown/expanding-popup";
import { dropdownSurface } from "@/components/shared/dropdown/surface";
import { cn } from "@/lib/utils";

import { STAT_LABEL } from "./section";

type MorePanelProps = {
  /** The card's name, for the panel's title and the button's spoken name ("More on Sales"). */
  title: string;
  /** The page the card counts from: the panel's main way forward. */
  href: string;
  /** "Open Orders". */
  openLabel: string;
  /** While the card loads: the button keeps its place but waits. */
  disabled?: boolean;
  children: React.ReactNode;
};

/**
 * A card's More (D6): a small button that grows into a large panel in place, with the detail behind the card and the
 * page it comes from as the main way forward. It closes with Esc, the close button or a tap outside. Built on the
 * house expanding popup, as every button that grows into a panel is.
 */
export function MorePanel({ title, href, openLabel, disabled, children }: MorePanelProps) {
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  return (
    <Popover.Root open={open} onOpenChange={setOpen}>
      <Popover.Trigger
        ref={trigger}
        disabled={disabled}
        aria-label={`More on ${title}`}
        className="inline-flex min-h-11 items-center gap-1.5 px-1 text-xs text-muted-foreground underline-offset-4 outline-none hover:text-foreground hover:underline focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50 sm:min-h-9 data-popup-open:text-foreground"
      >
        <Maximize2 aria-hidden className="size-3.5" strokeWidth={1.5} />
        More
      </Popover.Trigger>
      <LazyMotion features={domAnimation}>
        <AnimatePresence>
          {open ? (
            <Popover.Portal keepMounted key={title}>
              <Popover.Positioner side="bottom" align="end" sideOffset={overButton} collisionPadding={16} className="z-50">
                <ExpandingPopup triggerRef={trigger} className={cn(dropdownSurface, "w-[min(40rem,calc(100vw-2rem))] overflow-hidden p-0")}>
                  <div className="flex items-center justify-between gap-3 border-b border-border px-4 py-3 sm:px-5">
                    <Popover.Title className={STAT_LABEL}>{title}</Popover.Title>
                    <Popover.Close aria-label="Close" className="-mr-2 inline-flex size-11 items-center justify-center text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring sm:size-9">
                      <X aria-hidden className="size-4" strokeWidth={1.5} />
                    </Popover.Close>
                  </div>
                  <div className="grid max-h-[min(32rem,70vh)] gap-4 overflow-y-auto px-4 py-4 sm:px-5">{children}</div>
                  <div className="flex justify-end border-t border-border px-4 py-3 sm:px-5">
                    <Link
                      href={href}
                      onClick={() => setOpen(false)}
                      className="inline-flex min-h-11 items-center gap-1.5 bg-foreground px-4 text-sm text-background outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 sm:min-h-9"
                    >
                      {openLabel}
                      <ArrowUpRight aria-hidden className="size-4" strokeWidth={1.5} />
                    </Link>
                  </div>
                </ExpandingPopup>
              </Popover.Positioner>
            </Popover.Portal>
          ) : null}
        </AnimatePresence>
      </LazyMotion>
    </Popover.Root>
  );
}
