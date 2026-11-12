"use client";

import { Upload } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useEffect, useState } from "react";

import { duration, ease } from "@/lib/motion";

function carriesFiles(e: DragEvent): boolean {
  return Array.from(e.dataTransfer?.types ?? []).includes("Files");
}

type FileDropOverlayProps = {
  /** Turn it off for people who may not upload. */
  enabled: boolean;
  onFiles: (files: File[]) => void;
  title: string;
  text?: string;
};

/**
 * Drag files anywhere over the page and a calm full page overlay says where to let go.
 * Dropping outside this page's purpose never opens the file in the browser.
 */
export function FileDropOverlay({ enabled, onFiles, title, text }: FileDropOverlayProps) {
  const [active, setActive] = useState(false);
  const reduce = useReducedMotion();

  useEffect(() => {
    if (!enabled) return;
    // dragenter and dragleave fire for every child, so count them.
    let depth = 0;
    const enter = (e: DragEvent) => {
      if (!carriesFiles(e)) return;
      e.preventDefault();
      depth += 1;
      setActive(true);
    };
    const over = (e: DragEvent) => {
      if (!carriesFiles(e)) return;
      e.preventDefault();
      if (e.dataTransfer) e.dataTransfer.dropEffect = "copy";
    };
    const leave = (e: DragEvent) => {
      if (!carriesFiles(e)) return;
      depth = Math.max(0, depth - 1);
      if (depth === 0) setActive(false);
    };
    const drop = (e: DragEvent) => {
      if (!carriesFiles(e)) return;
      e.preventDefault();
      depth = 0;
      setActive(false);
      const files = Array.from(e.dataTransfer?.files ?? []);
      if (files.length > 0) onFiles(files);
    };
    window.addEventListener("dragenter", enter);
    window.addEventListener("dragover", over);
    window.addEventListener("dragleave", leave);
    window.addEventListener("drop", drop);
    return () => {
      window.removeEventListener("dragenter", enter);
      window.removeEventListener("dragover", over);
      window.removeEventListener("dragleave", leave);
      window.removeEventListener("drop", drop);
      setActive(false);
    };
  }, [enabled, onFiles]);

  return (
    <AnimatePresence>
      {active ? (
        <motion.div
          key="drop"
          aria-hidden
          className="pointer-events-none fixed inset-0 z-50 flex items-center justify-center bg-background/85 p-6 backdrop-blur-sm"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: reduce ? 0 : duration.fast, ease }}
        >
          <div className="flex max-w-sm flex-col items-center gap-3 border border-dashed border-foreground px-10 py-14 text-center">
            <Upload aria-hidden strokeWidth={1.25} className="size-7 text-foreground" />
            <p className="font-display text-xl text-foreground">{title}</p>
            {text ? <p className="text-sm text-muted-foreground">{text}</p> : null}
          </div>
        </motion.div>
      ) : null}
    </AnimatePresence>
  );
}
