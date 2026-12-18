"use client";

import { TriangleAlert } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";

import { Reveal } from "./reveal";

type FormModalProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  submitLabel: string;
  /** Button text while saving, for example "Saving". */
  savingLabel?: string;
  pending?: boolean;
  submitDisabled?: boolean;
  destructive?: boolean;
  /** An error that is not about one field. */
  error?: string | null;
  onSubmit: () => void;
  /** A form in steps: the left button goes back a step instead of cancelling. */
  onBack?: () => void;
  children?: React.ReactNode;
};

/**
 * Every form in Mission Control opens in this. While saving the button says so,
 * the fields are the caller's to disable, and the dialog cannot be dismissed.
 */
export function FormModal({
  open,
  onOpenChange,
  title,
  description,
  submitLabel,
  savingLabel = "Saving",
  pending = false,
  submitDisabled = false,
  destructive = false,
  error,
  onSubmit,
  onBack,
  children,
}: FormModalProps) {
  return (
    <Dialog
      open={open}
      disablePointerDismissal={pending}
      onOpenChange={(next, details) => {
        if (!next && pending) {
          details.cancel();
          return;
        }
        onOpenChange(next);
      }}
    >
      <DialogContent showCloseButton={!pending} className="sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="flex items-start gap-2 font-display text-lg leading-snug">
            {destructive ? <TriangleAlert aria-hidden className="mt-1 size-4 shrink-0 text-danger" strokeWidth={1.5} /> : null}
            {title}
          </DialogTitle>
          {description ? <DialogDescription>{description}</DialogDescription> : null}
        </DialogHeader>
        <form
          noValidate
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            // React passes a submit up through the dialog's portal: a dialog opened inside a form must never submit it.
            e.stopPropagation();
            if (!pending) onSubmit();
          }}
        >
          {children}
          <Reveal show={!!error}>
            <p role="alert" className="text-sm text-danger">
              {error}
            </p>
          </Reveal>
          <DialogFooter>
            <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={pending} onClick={onBack ?? (() => onOpenChange(false))}>
              {onBack ? "Back" : "Cancel"}
            </Button>
            <Button type="submit" variant={destructive ? "destructive" : "default"} className="h-11 px-4 sm:h-9" disabled={pending || submitDisabled}>
              {pending ? savingLabel : submitLabel}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
