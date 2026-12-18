"use client";

import { useId, useState } from "react";
import { TextQuote } from "lucide-react";

import { TitleIcon } from "@/components/shared/title-icon";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { errorMessage } from "@/lib/api/client";

import { describePhoto, useUpdateMedia } from "../api/hooks";
import type { MediaAsset } from "../api/schemas";
import { ALT_MAX } from "../lib/upload-state";

/** The description of the image. Everyone sees it, people who manage media can change it. */
export function AltTextForm({ asset, canEdit }: { asset: MediaAsset; canEdit: boolean }) {
  const id = useId();
  const update = useUpdateMedia();
  const [draft, setDraft] = useState<string | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  const [note, showNote] = useTransientMessage(3000);
  const text = draft ?? asset.alt_text;
  const clean = text.trim();
  const changed = clean !== asset.alt_text.trim();
  const empty = clean.length === 0;

  if (!canEdit) {
    return (
      <section className="flex flex-col gap-1.5 px-4 py-5 sm:px-5">
        <h3 className="flex items-center gap-2 text-sm font-medium text-foreground"><TitleIcon icon={TextQuote} />Description</h3>
        <p className="text-sm text-foreground text-pretty">{asset.alt_text}</p>
      </section>
    );
  }

  const save = async () => {
    if (empty) {
      setProblem("Describe the photo in a few words.");
      return;
    }
    setProblem(null);
    try {
      await update.mutateAsync({ id: asset.id, alt_text: clean });
      setDraft(null);
      showNote("Description saved.");
    } catch (e) {
      setProblem(errorMessage(e));
    }
  };

  return (
    <form
      noValidate
      className="flex flex-col gap-3 px-4 py-5 sm:px-5"
      onSubmit={(e) => {
        e.preventDefault();
        if (changed && !update.isPending) void save();
      }}
    >
      <FormField
        id={id}
        label="Description"
        hint="Say what is in the photo, for someone who cannot see it."
        error={problem ?? undefined}
        ai={{
          field: "media.alt",
          value: text,
          onChange: (v) => {
            setDraft(v);
            setProblem(null);
          },
          disabled: update.isPending,
          fill: () => describePhoto(asset.id),
          fillFrom: "the photo",
        }}
      >
        <Textarea
          {...fieldProps(id, problem ?? undefined, true)}
          value={text}
          maxLength={ALT_MAX}
          rows={3}
          disabled={update.isPending}
          onChange={(e) => {
            setDraft(e.target.value);
            setProblem(null);
          }}
        />
      </FormField>
      <div className="flex items-center justify-between gap-3">
        <p className="text-xs text-muted-foreground tabular-nums" role="status">
          {note ?? `${text.length} of ${ALT_MAX} characters`}
        </p>
        <Button type="submit" className="h-11 px-4 sm:h-9" disabled={!changed || update.isPending}>
          {update.isPending ? "Saving" : "Save description"}
        </Button>
      </div>
    </form>
  );
}
