"use client";

import { useId, useState } from "react";

import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { RecoveryCodesPanel } from "@/features/auth/components/invite-codes-step";

type Props = { codes: string[] | null; email: string; onClose: () => void };

/** Shows freshly made recovery codes once. It cannot be closed until the person says they saved them. */
export function NewCodesDialog({ codes, email, onClose }: Props) {
  const [saved, setSaved] = useState(false);
  const checkId = useId();
  return (
    <Dialog
      open={codes !== null}
      disablePointerDismissal
      onOpenChange={(open, details) => {
        if (!open && !saved) {
          details.cancel();
          return;
        }
        if (!open) {
          setSaved(false);
          onClose();
        }
      }}
    >
      <DialogContent showCloseButton={false} className="sm:max-w-md">
        {codes ? (
          <>
            <DialogHeader>
              <DialogTitle className="font-display text-lg leading-snug">Your new recovery codes</DialogTitle>
              <DialogDescription>Your old codes no longer work. These are shown only now, so keep them somewhere safe.</DialogDescription>
            </DialogHeader>
            <RecoveryCodesPanel codes={codes} email={email} />
            <div className="flex items-start gap-3">
              <Checkbox id={checkId} checked={saved} onCheckedChange={(v) => setSaved(v === true)} className="mt-0.5" />
              <Label htmlFor={checkId} className="items-start text-sm leading-snug font-normal">
                I have saved these codes
              </Label>
            </div>
            <DialogFooter>
              <Button
                type="button"
                className="h-11 px-4 sm:h-9"
                disabled={!saved}
                onClick={() => {
                  setSaved(false);
                  onClose();
                }}
              >
                Done
              </Button>
            </DialogFooter>
          </>
        ) : null}
      </DialogContent>
    </Dialog>
  );
}
