"use client";

import { Sparkles } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import { useState } from "react";
import { useFormContext } from "react-hook-form";

import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";

import { type SeoAction, useAiReady, useSeoDraft } from "../api/ai";
import type { ProductFormValues } from "../lib/product-form";

const MENU: { action: SeoAction; label: string }[] = [
  { action: "write", label: "Write again from the product" },
  { action: "rephrase", label: "Rephrase" },
  { action: "shorter", label: "Shorter" },
  { action: "luxury", label: "More luxurious" },
];

type Before = { title: string; description: string } | null;

/**
 * The AI button of a product's SEO box. With both boxes empty one press writes from the product; with text in
 * them it offers a menu. The answer lands as unsaved text: Save keeps it, Undo puts back what was there.
 */
export function useSeoAi(productId: string, disabled: boolean) {
  const { can } = useSession();
  const editor = can("catalog.manage");
  const ready = useAiReady(editor && !disabled).data?.ready ?? false;
  const draft = useSeoDraft(productId);
  const { getValues, setValue } = useFormContext<ProductFormValues>();
  const [before, setBefore] = useState<Before>(null);
  const [note, setNote] = useState("");

  const run = (action: SeoAction) => {
    setNote("");
    const was = { title: getValues("seo_title"), description: getValues("seo_description") };
    draft.mutate({ action, ...was }, {
      onSuccess: (d) => {
        setBefore(was);
        setValue("seo_title", d.title, { shouldDirty: true });
        setValue("seo_description", d.description, { shouldDirty: true });
        setNote(d.problems.length ? `Check before saving: ${d.problems.join(" ")}` : "A suggestion. Save keeps it.");
      },
      onError: (e) => setNote(errorMessage(e)),
    });
  };
  const undo = () => {
    if (!before) return;
    setValue("seo_title", before.title, { shouldDirty: true });
    setValue("seo_description", before.description, { shouldDirty: true });
    setBefore(null);
    setNote("");
  };
  return { show: editor && ready && !disabled, pending: draft.isPending, run, note, canUndo: !!before, undo, empty: () => !getValues("seo_title").trim() && !getValues("seo_description").trim() };
}

export function SeoAiButton({ ai }: { ai: ReturnType<typeof useSeoAi> }) {
  const reduce = useReducedMotion();
  const [menu, setMenu] = useState(false);
  // Both boxes empty: the press writes at once and the menu stays shut.
  const onOpenChange = (open: boolean) => {
    if (open && ai.empty()) {
      ai.run("write");
      return;
    }
    setMenu(open);
  };
  if (!ai.show) return null;
  const icon = (
    <motion.span aria-hidden className="inline-flex" animate={ai.pending && !reduce ? { rotate: 360 } : { rotate: 0 }} transition={ai.pending ? { duration: 0.9, ease: "easeInOut", repeat: Infinity } : { duration: 0 }}>
      <Sparkles strokeWidth={1.5} className="size-4" />
    </motion.span>
  );
  const label = ai.pending ? "Writing" : "Write with AI";
  return (
    <DropdownMenu open={menu} onOpenChange={onOpenChange}>
      <DropdownMenuTrigger
        render={
          <Button
            type="button"
            variant="outline"
            className="h-11 gap-2 sm:h-9"
            disabled={ai.pending}
          />
        }
      >
        {icon}
        {label}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-56">
        {MENU.map((m) => (
          <DropdownMenuItem key={m.action} className="min-h-11 px-2 md:min-h-9" onClick={() => ai.run(m.action)}>
            {m.label}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function SeoAiNote({ ai }: { ai: ReturnType<typeof useSeoAi> }) {
  if (!ai.note && !ai.canUndo) return null;
  return (
    <p role="status" aria-live="polite" className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
      {ai.note}
      {ai.canUndo ? (
        <button type="button" onClick={ai.undo} className="inline-flex min-h-11 items-center text-foreground underline underline-offset-4 sm:min-h-8">
          Undo
        </button>
      ) : null}
    </p>
  );
}
