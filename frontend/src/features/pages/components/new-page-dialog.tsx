"use client";

import { BookOpen, Droplets, RotateCcw, Ruler, Truck, type LucideIcon } from "lucide-react";
import { useId, useState } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

import { LIMITS } from "../lib/sections";
import { slugError, slugify } from "../lib/pages-form";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The web addresses the other pages already use. */
  taken: readonly string[];
  pending: boolean;
  error: string | null;
  /** done closes the form and clears it, once the page is made. */
  onCreate: (title: string, slug: string, done: () => void) => void;
};

/** Pages most houses need, one tap to start (E8d). Only the title and address: the words are the team's own. */
const STARTS: readonly { title: string; slug: string; icon: LucideIcon }[] = [
  { title: "Our story", slug: "our-story", icon: BookOpen },
  { title: "Shipping", slug: "shipping", icon: Truck },
  { title: "Returns", slug: "returns", icon: RotateCcw },
  { title: "Size guide", slug: "size-guide", icon: Ruler },
  { title: "Care guide", slug: "care-guide", icon: Droplets },
];

/** Asks for a title and a web address, which follows the title until it is typed over. */
export function NewPageDialog({ open, onOpenChange, taken, pending, error, onCreate }: Props) {
  const ids = { title: useId(), slug: useId() };
  const [title, setTitle] = useState("");
  const [slug, setSlug] = useState("");
  const [edited, setEdited] = useState(false);
  const [tried, setTried] = useState(false);
  const titleError = tried && !title.trim() ? "Give the page a title." : tried && [...title.trim()].length > LIMITS.pageTitle ? `Keep the title to ${LIMITS.pageTitle} characters or fewer.` : undefined;
  const addressError = tried ? (slugError(slug, taken) ?? undefined) : undefined;
  const starts = STARTS.filter((s) => !taken.includes(s.slug));
  const change = (o: boolean) => {
    onOpenChange(o);
    if (!o) {
      setTitle("");
      setSlug("");
      setEdited(false);
      setTried(false);
    }
  };
  return (
    <FormModal
      open={open}
      onOpenChange={change}
      title="New page"
      description="It starts hidden from the store. Add its sections, then publish."
      submitLabel="Create page"
      savingLabel="Creating"
      pending={pending}
      error={error}
      onSubmit={() => {
        setTried(true);
        if (!title.trim() || [...title.trim()].length > LIMITS.pageTitle || slugError(slug, taken)) return;
        onCreate(title.trim(), slug.trim(), () => change(false));
      }}
    >
      {starts.length > 0 && (
        <div role="group" aria-label="Start from" className="grid gap-2">
          <p className="text-xs tracking-label text-muted-foreground uppercase">Start from</p>
          <div className="flex flex-wrap gap-2">
            {starts.map((s) => (
              <Button
                key={s.slug}
                type="button"
                variant="outline"
                aria-pressed={title === s.title && slug === s.slug}
                className="h-11 gap-2 px-3 aria-pressed:border-foreground sm:h-9"
                disabled={pending}
                onClick={() => {
                  setTitle(s.title);
                  setSlug(s.slug);
                  setEdited(false);
                }}
              >
                <s.icon aria-hidden strokeWidth={1.5} className="size-4" />
                {s.title}
              </Button>
            ))}
          </div>
        </div>
      )}
      <FormField id={ids.title} label="Title" error={titleError}>
        <Input
          {...fieldProps(ids.title, titleError)}
          value={title}
          disabled={pending}
          autoComplete="off"
          className="h-11 text-base sm:h-9 sm:text-sm"
          onChange={(e) => {
            setTitle(e.target.value);
            if (!edited) setSlug(slugify(e.target.value));
          }}
        />
      </FormField>
      <FormField id={ids.slug} label="Web address" error={addressError} hint={`Shoppers see it as /pages/${slug || "web-address"}`}>
        <Input
          {...fieldProps(ids.slug, addressError, true)}
          value={slug}
          disabled={pending}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          className="h-11 text-base sm:h-9 sm:text-sm"
          onChange={(e) => {
            setEdited(true);
            setSlug(e.target.value.toLowerCase());
          }}
        />
      </FormField>
    </FormModal>
  );
}
