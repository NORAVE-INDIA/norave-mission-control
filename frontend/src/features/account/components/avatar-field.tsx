"use client";

import { Crop, ImageUp, Trash2 } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { UserAvatar } from "@/components/shared/user-avatar";
import { Button } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";

import { fetchAvatarBlob, useRemoveAvatar } from "../api/hooks";
import { checkPhoto, PHOTO_ACCEPT } from "../lib/avatar-image";
import { AvatarCropDialog } from "./avatar-crop-dialog";

const BUTTON = "h-11 px-4 sm:h-9";

/** The profile picture on the account page: upload, crop again, replace or remove it. */
export function AvatarField() {
  const { session } = useSession();
  const { full_name, avatar_url } = session.user;
  const input = useRef<HTMLInputElement>(null);
  const loading = useRef<AbortController | null>(null);
  const [cropping, setCropping] = useState(false);
  const [blob, setBlob] = useState<Blob | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [pickError, setPickError] = useState<string | null>(null);
  const [confirmRemove, setConfirmRemove] = useState(false);
  const remove = useRemoveAvatar();

  useEffect(() => () => loading.current?.abort(), []);

  const stopLoading = () => {
    loading.current?.abort();
    loading.current = null;
  };

  const choose = () => {
    setPickError(null);
    input.current?.click();
  };

  const picked = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = ""; // the same photo can be picked again
    if (!file) return;
    const problem = checkPhoto(file);
    if (problem) {
      setPickError(problem);
      return;
    }
    stopLoading();
    setPickError(null);
    setLoadError(null);
    setBlob(file);
    setCropping(true);
  };

  const edit = () => {
    stopLoading();
    const ctrl = new AbortController();
    loading.current = ctrl;
    setPickError(null);
    setLoadError(null);
    setBlob(null);
    setCropping(true);
    fetchAvatarBlob(ctrl.signal).then(
      (b) => {
        if (!ctrl.signal.aborted) setBlob(b);
      },
      (err: unknown) => {
        if (!ctrl.signal.aborted) setLoadError(errorMessage(err));
      },
    );
  };

  const closeCrop = (open: boolean) => {
    if (open) return;
    stopLoading();
    setCropping(false);
    setBlob(null);
    setLoadError(null);
    setPickError(null);
  };

  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:gap-4">
      <UserAvatar name={full_name} src={avatar_url} className="size-20 text-lg" />
      <div className="flex flex-col gap-2">
        <div className="flex flex-wrap gap-2">
          {avatar_url ? (
            <>
              <Button variant="outline" className={BUTTON} onClick={edit}>
                <Crop aria-hidden strokeWidth={1.5} />
                Edit
              </Button>
              <Button variant="outline" className={BUTTON} onClick={choose}>
                <ImageUp aria-hidden strokeWidth={1.5} />
                Change photo
              </Button>
              <Button
                variant="outline"
                className={BUTTON}
                onClick={() => {
                  remove.reset();
                  setConfirmRemove(true);
                }}
              >
                <Trash2 aria-hidden strokeWidth={1.5} />
                Remove
              </Button>
            </>
          ) : (
            <Button variant="outline" className={BUTTON} onClick={choose}>
              <ImageUp aria-hidden strokeWidth={1.5} />
              Upload photo
            </Button>
          )}
        </div>
        {pickError && !cropping ? (
          <p role="alert" className="text-xs text-danger">
            {pickError}
          </p>
        ) : null}
      </div>
      <input ref={input} type="file" accept={PHOTO_ACCEPT} className="sr-only" tabIndex={-1} aria-hidden onChange={picked} />

      <AvatarCropDialog
        open={cropping}
        onOpenChange={closeCrop}
        blob={blob}
        loadError={loadError}
        onPicked={picked}
        pickError={cropping ? pickError : null}
        onSaved={() => closeCrop(false)}
      />
      <ConfirmDialog
        open={confirmRemove}
        onOpenChange={(open) => {
          if (!open) setConfirmRemove(false);
        }}
        title="Remove your profile picture?"
        description="Your initials show instead. You can upload a new photo at any time."
        confirmLabel="Remove"
        pendingLabel="Removing"
        destructive
        pending={remove.isPending}
        error={remove.isError ? errorMessage(remove.error) : null}
        onConfirm={() => remove.mutate(undefined, { onSuccess: () => setConfirmRemove(false) })}
      />
    </div>
  );
}
