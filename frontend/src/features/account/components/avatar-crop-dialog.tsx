"use client";

import { ImageUp } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";

import { FormModal } from "@/components/shared/form-modal";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import type { CropRect } from "@/features/media/api/schemas";
import { CropFrame } from "@/features/media/components/crop-frame";
import { centredCrop } from "@/features/media/lib/crop";

import { avatarError, useSaveAvatar } from "../api/hooks";
import { loadPicture, MSG_PHOTO_READ, PHOTO_ACCEPT, renderAvatar, type Picture } from "../lib/avatar-image";

type Opened = { blob: Blob; pic?: Picture; error?: string };

/** Opens the photo for cropping and lets it go again when the photo changes or the dialog closes. */
function usePicture(blob: Blob | null): Opened | null {
  const [opened, setOpened] = useState<Opened | null>(null);
  useEffect(() => {
    if (!blob) return;
    let alive = true;
    let made: Picture | null = null;
    loadPicture(blob).then(
      (pic) => {
        if (!alive) {
          pic.release();
          return;
        }
        made = pic;
        setOpened({ blob, pic });
      },
      () => {
        if (alive) setOpened({ blob, error: MSG_PHOTO_READ });
      },
    );
    return () => {
      alive = false;
      made?.release();
    };
  }, [blob]);
  return opened && opened.blob === blob ? opened : null;
}

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The photo to crop: a new one, or the current picture when editing. Null while it loads. */
  blob: Blob | null;
  /** Why the photo could not be loaded (the current picture when editing). */
  loadError: string | null;
  /** Another photo was picked inside the dialog. */
  onPicked: (e: React.ChangeEvent<HTMLInputElement>) => void;
  /** Why the picked photo cannot be used. */
  pickError: string | null;
  /** Called once the picture is saved. */
  onSaved: () => void;
};

/** Square crop of a photo for the profile picture. Only the crop is kept, shrunk to at most 512 by 512. */
export function AvatarCropDialog({ open, onOpenChange, blob, loadError, onPicked, pickError, onSaved }: Props) {
  const hintId = useId();
  const input = useRef<HTMLInputElement>(null);
  const opened = usePicture(blob);
  const pic = opened?.pic ?? null;
  const save = useSaveAvatar();
  const [rendering, setRendering] = useState(false);
  const [renderError, setRenderError] = useState<string | null>(null);
  // The frame belongs to one photo: a new photo starts from its middle again.
  const [frame, setFrame] = useState<{ pic: Picture; rect: CropRect } | null>(null);
  const rect = pic ? (frame && frame.pic === pic ? frame.rect : centredCrop({ w: pic.width, h: pic.height }, 1)) : null;
  const pending = rendering || save.isPending;
  const error = pickError ?? loadError ?? opened?.error ?? renderError ?? (save.isError ? avatarError(save.error) : null);

  const close = (next: boolean) => {
    if (!next) {
      save.reset();
      setRenderError(null);
    }
    onOpenChange(next);
  };

  const submit = async () => {
    if (!pic || !rect) return;
    setRenderError(null);
    save.reset();
    setRendering(true);
    let picture: Blob;
    try {
      picture = await renderAvatar(pic, rect);
    } catch (e) {
      setRenderError(e instanceof Error && e.message ? e.message : MSG_PHOTO_READ);
      return;
    } finally {
      setRendering(false);
    }
    save.mutate(picture, { onSuccess: onSaved });
  };

  return (
    <FormModal
      open={open}
      onOpenChange={close}
      title="Profile picture"
      description="Move the square and drag its corners to choose what shows."
      submitLabel="Save"
      savingLabel="Saving"
      pending={pending}
      submitDisabled={!pic}
      error={error}
      onSubmit={() => void submit()}
    >
      {pic && rect ? (
        <div className="grid gap-2">
          <CropFrame
            src={pic.url}
            img={{ w: pic.width, h: pic.height }}
            ratio={1}
            rect={rect}
            onChange={(next) => setFrame({ pic, rect: next })}
            label="Profile picture crop frame"
            hintId={hintId}
            disabled={pending}
          />
          <p id={hintId} className="text-xs text-muted-foreground">
            Arrow keys move the square, plus and minus resize it.
          </p>
        </div>
      ) : opened?.error || loadError ? null : (
        <Skeleton className="mx-auto aspect-square w-full max-w-72" />
      )}
      <Button type="button" variant="outline" className="h-11 w-full px-4 sm:h-9 sm:w-fit" disabled={pending} onClick={() => input.current?.click()}>
        <ImageUp aria-hidden strokeWidth={1.5} />
        Choose another photo
      </Button>
      <input ref={input} type="file" accept={PHOTO_ACCEPT} className="sr-only" tabIndex={-1} aria-hidden onChange={onPicked} />
    </FormModal>
  );
}
