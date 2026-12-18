"use client";

import { ChevronDown, type LucideIcon } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import { usePathname } from "next/navigation";
import { createElement, useId, useState } from "react";

import { Reveal } from "@/components/shared/reveal";
import { pageIcon } from "@/components/shell/nav";
import { duration, easeInOut } from "@/lib/motion";

/** A page's note as its first sentence and the rest, so the page says what it is in one line (E10a). */
export function splitNote(text: string): [string, string] {
  const at = text.search(/[.!?]\s+\S/);
  return at < 0 ? [text, ""] : [text.slice(0, at + 1), text.slice(at + 1).trim()];
}

/** The page's menu icon beside its title, so the page is known before a word is read (E10a). None off the menu. */
/** `icon` is for a page that is not in the menu (Your account); every other page takes its menu icon. */
export function PageMark({ icon: own }: { icon?: LucideIcon }) {
  const pathname = usePathname() ?? "";
  const icon = own ?? pageIcon(pathname);
  if (!icon) return null;
  return (
    <span aria-hidden className="grid size-9 shrink-0 place-items-center border border-border text-foreground sm:size-10">
      {createElement(icon, { className: "size-[1.125rem] sm:size-5", strokeWidth: 1.5 })}
    </span>
  );
}

/** The page's note: its first sentence, and the rest behind More, so nobody has to read a paragraph to start. */
export function PageNote({ text }: { text: string }) {
  const [first, rest] = splitNote(text);
  const [open, setOpen] = useState(false);
  const reduce = useReducedMotion();
  const id = useId();
  return (
    <div className="text-sm text-muted-foreground">
      <p>
        {first}
        {rest ? (
          <button
            type="button"
            aria-expanded={open}
            aria-controls={id}
            onClick={() => setOpen((o) => !o)}
            className="ml-1.5 inline-flex min-h-6 items-center gap-0.5 align-baseline text-xs tracking-label text-foreground uppercase underline-offset-4 hover:underline focus-visible:underline focus-visible:outline-none max-sm:min-h-11"
          >
            {open ? "Less" : "More"}
            <motion.span aria-hidden className="inline-flex" animate={{ rotate: open && !reduce ? 180 : 0 }} transition={{ duration: duration.fast, ease: easeInOut }}>
              <ChevronDown className="size-3.5" strokeWidth={1.5} />
            </motion.span>
          </button>
        ) : null}
      </p>
      {rest ? (
        <div id={id}>
          <Reveal show={open}>
            <p className="pt-1">{rest}</p>
          </Reveal>
        </div>
      ) : null}
    </div>
  );
}
