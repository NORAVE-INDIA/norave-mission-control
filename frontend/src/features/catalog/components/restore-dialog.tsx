"use client";

import { useId, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";

type Target = { id: string; name: string };

type Props = {
  /** What to bring back. Nothing is shown while this is null. */
  target: Target | null;
  /** "product" or "collection", for the wording. */
  noun: "product" | "collection";
  /** Does the restore. `slug` is sent only after the old web address turned out to be taken. */
  run: (id: string, slug?: string) => Promise<unknown>;
  onClose: () => void;
  onRestored: (target: Target) => void;
};

/** Brings a product or collection back from the trash. If its web address was taken meanwhile, asks for a free one. */
export function RestoreDialog({ target, ...rest }: Props) {
  return target ? <Body key={target.id} target={target} {...rest} /> : null;
}

function Body({ target, noun, run, onClose, onRestored }: Omit<Props, "target"> & { target: Target }) {
  const slugId = useId();
  const [pending, setPending] = useState(false);
  const [needSlug, setNeedSlug] = useState(false);
  const [slug, setSlug] = useState("");
  const [error, setError] = useState<string | null>(null);

  const go = async () => {
    setError(null);
    setPending(true);
    try {
      await run(target.id, needSlug ? slug.trim() : undefined);
      onRestored(target);
      onClose();
    } catch (e) {
      if (e instanceof ApiError && e.code === "SLUG_TAKEN") {
        setNeedSlug(true);
        setError(`That web address is already used by another ${noun}. Type a different one.`);
      } else setError(errorMessage(e));
      setPending(false);
    }
  };

  return (
    <ConfirmDialog open onOpenChange={(o) => !o && onClose()} title={`Restore ${target.name}?`} description={noun === "product" ? "It comes back as a draft with its images that are still in the library." : "It comes back as a draft."} confirmLabel="Restore" pendingLabel="Restoring" pending={pending} error={needSlug ? null : error} onConfirm={() => void go()}>
      {needSlug ? (
        <FormField id={slugId} label="New web address" error={error ?? undefined} hint="Lower case letters, numbers and hyphens">
          <Input {...fieldProps(slugId, error ?? undefined, true)} value={slug} onChange={(e) => setSlug(e.target.value)} autoComplete="off" disabled={pending} className="h-11 text-base sm:h-9 sm:text-sm" />
        </FormField>
      ) : null}
    </ConfirmDialog>
  );
}
