"use client";

import { useId, useState } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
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
  onCreate: (title: string, slug: string) => void;
};

/** Asks for a title and a web address, which follows the title until it is typed over. */
export function NewPageDialog({ open, onOpenChange, taken, pending, error, onCreate }: Props) {
  const ids = { title: useId(), slug: useId() };
  const [title, setTitle] = useState("");
  const [slug, setSlug] = useState("");
  const [edited, setEdited] = useState(false);
  const [tried, setTried] = useState(false);
  const titleError = tried && !title.trim() ? "Give the page a title." : tried && [...title.trim()].length > LIMITS.pageTitle ? `Keep the title to ${LIMITS.pageTitle} characters or fewer.` : undefined;
  const addressError = tried ? (slugError(slug, taken) ?? undefined) : undefined;
  return (
    <FormModal
      open={open}
      onOpenChange={(o) => {
        onOpenChange(o);
        if (!o) {
          setTitle("");
          setSlug("");
          setEdited(false);
          setTried(false);
        }
      }}
      title="New page"
      description="It starts hidden from the store. Add its sections, then publish."
      submitLabel="Create page"
      savingLabel="Creating"
      pending={pending}
      error={error}
      onSubmit={() => {
        setTried(true);
        if (!title.trim() || [...title.trim()].length > LIMITS.pageTitle || slugError(slug, taken)) return;
        onCreate(title.trim(), slug.trim());
      }}
    >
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
      <FormField id={ids.slug} label="Web address" error={addressError} hint={`Shoppers see it as /${slug || "web-address"}`}>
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
