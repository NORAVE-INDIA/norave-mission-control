"use client";

import { useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useDeleteMedia } from "../api/hooks";

type Props = {
  id: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Places that use the image, from the details already on screen. */
  places: string[];
  onDeleted: () => void;
};

/**
 * Moves an image to Trash. When it is used somewhere the places are listed and the
 * button says "Delete anyway". If the server finds more places than we knew of, it lists those.
 */
export function DeleteMediaDialog({ id, open, onOpenChange, places, onDeleted }: Props) {
  const remove = useDeleteMedia();
  const [found, setFound] = useState<string[] | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  const shown = found ?? places;
  const used = shown.length > 0;

  const run = async () => {
    setProblem(null);
    try {
      await remove.mutateAsync({ id, force: used });
      onDeleted();
    } catch (e) {
      if (e instanceof ApiError && e.code === "MEDIA_IN_USE") {
        setFound((e.fields?.usages ?? "").split("\n").filter(Boolean));
        setProblem(e.message);
      } else {
        setProblem(errorMessage(e));
      }
    }
  };

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) {
          setFound(null);
          setProblem(null);
        }
        onOpenChange(next);
      }}
      title={used ? "This image is in use" : "Delete this image?"}
      description={used ? `It is used in ${shown.length === 1 ? "1 place" : `${shown.length} places`}. If you delete it, those places lose the image.` : "It moves to Trash. You can bring it back from there."}
      confirmLabel={used ? "Delete anyway" : "Delete"}
      pendingLabel="Deleting"
      pending={remove.isPending}
      destructive
      error={problem && !found ? problem : null}
      onConfirm={() => void run()}
    >
      {used ? (
        <ul className="flex flex-col gap-1.5 border border-border bg-surface p-3 text-sm text-foreground">
          {shown.map((p) => (
            <li key={p}>{p}</li>
          ))}
        </ul>
      ) : null}
    </ConfirmDialog>
  );
}
