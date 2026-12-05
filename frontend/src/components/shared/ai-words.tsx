"use client";

import { useMutation } from "@tanstack/react-query";
import { Sparkles } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import { useEffect, useRef, useState } from "react";
import { z } from "zod";

import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { apiSend, errorMessage } from "@/lib/api/client";

/** AI help on a field (Phase D, De): which field it is to the server, its words now, and how to set new ones. */
export type AiWords = {
  /** The server's key for the field, for example "site.announcement". */
  field: string;
  value: string;
  onChange: (value: string) => void;
  disabled?: boolean;
};

export type AiAction = "rephrase" | "shorter" | "brief" | "luxury";

const MENU: { action: AiAction; label: string }[] = [
  { action: "rephrase", label: "Rephrase" },
  { action: "shorter", label: "Shorter" },
  { action: "brief", label: "Brief, one line" },
  { action: "luxury", label: "More luxurious" },
];

const answerSchema = z.object({ text: z.string(), problems: z.array(z.string()).default([]) });

/**
 * The AI menu by a field's label: it reworks the words in the box and puts the answer in it unsaved, with Undo. Only
 * the words in the box go out. Empty boxes have nothing to rework, so the menu waits for words.
 */
export function AiWordsMenu({ label, ai }: { label: string; ai: AiWords }) {
  const reduce = useReducedMotion();
  const [before, setBefore] = useState<string | null>(null);
  const [note, setNote] = useState("");
  // The box's words now, read when the answer arrives: words typed while AI was writing are never overwritten.
  const latest = useRef(ai.value);
  useEffect(() => {
    latest.current = ai.value;
  });
  const ask = useMutation({
    mutationFn: (action: AiAction) => apiSend("POST", "/v1/ai/text", { field: ai.field, action, text: ai.value }, answerSchema, { timeoutMs: 55_000 }),
  });
  const run = (action: AiAction) => {
    setNote("");
    const was = ai.value;
    ask.mutate(action, {
      onSuccess: (d) => {
        if (latest.current !== was) {
          setNote("The words changed while AI was writing, so its answer was set aside.");
          return;
        }
        setBefore(was);
        ai.onChange(d.text);
        setNote(d.problems.length ? `Check before saving: ${d.problems.join(" ")}` : "A suggestion. Save keeps it.");
      },
      onError: (e) => setNote(errorMessage(e)),
    });
  };
  const undo = () => {
    if (before === null) return;
    ai.onChange(before);
    setBefore(null);
    setNote("");
  };
  const empty = !ai.value.trim();
  return (
    <>
      {before !== null ? (
        <Button type="button" variant="ghost" className="-my-2 h-11 px-2 text-xs sm:-my-1 sm:h-7" onClick={undo} aria-label={`Undo the AI words in ${label}`}>
          Undo
        </Button>
      ) : null}
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              type="button"
              variant="ghost"
              aria-label={`AI help with ${label}`}
              title={empty ? "Write some words first, then ask AI to help with them." : undefined}
              className="-my-2 h-11 gap-1.5 px-2 text-xs text-muted-foreground hover:text-foreground sm:-my-1 sm:h-7"
              disabled={ai.disabled || ask.isPending || empty}
            />
          }
        >
          <motion.span aria-hidden className="inline-flex" animate={ask.isPending && !reduce ? { rotate: 360 } : { rotate: 0 }} transition={ask.isPending ? { duration: 0.9, ease: "easeInOut", repeat: Infinity } : { duration: 0 }}>
            <Sparkles strokeWidth={1.5} className="size-3.5" />
          </motion.span>
          {ask.isPending ? "Writing" : "AI"}
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-52">
          {MENU.map((m) => (
            <DropdownMenuItem key={m.action} className="min-h-11 px-2 md:min-h-9" onClick={() => run(m.action)}>
              {m.label}
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      {note ? (
        <p role="status" className="order-last basis-full text-xs text-pretty text-muted-foreground">
          {note}
        </p>
      ) : null}
    </>
  );
}

/** AI help for each field of a card: `a("text")` is that field's AiWords, or undefined when the person cannot edit. */
export function aiFor<T extends object>(prefix: string, values: T, set: (k: keyof T & string, value: string) => void, { canEdit, disabled }: { canEdit: boolean; disabled: boolean }) {
  return (k: keyof T & string, field = `${prefix}.${k}`): AiWords | undefined => {
    const value = values[k];
    if (!canEdit || typeof value !== "string") return undefined;
    return { field, value, onChange: (v) => set(k, v), disabled };
  };
}
