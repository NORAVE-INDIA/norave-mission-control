import type { AiWords } from "@/components/shared/ai-words";
import { LabelRow, type Restore } from "@/components/shared/restore-default";
import { cn } from "@/lib/utils";

/** The id, invalid and described-by attributes a field needs so its label and error are read out. */
export function fieldProps(id: string, error?: string, hint?: boolean) {
  const described = [error ? `${id}-error` : null, hint ? `${id}-hint` : null].filter(Boolean).join(" ");
  return { id, "aria-invalid": error ? (true as const) : undefined, "aria-describedby": described || undefined };
}

type FormFieldProps = {
  id: string;
  label: string;
  error?: string;
  hint?: React.ReactNode;
  children: React.ReactNode;
  className?: string;
  /** The field's default and how to put it back: shows Restore default by the label (Phase D). */
  restore?: Restore;
  /** AI help with the field's words (Phase D, De). */
  ai?: AiWords;
};

/** Label, control and an in place error. The control gets `fieldProps(id, error)`. */
export function FormField({ id, label, error, hint, children, className, restore, ai }: FormFieldProps) {
  return (
    <div className={cn("flex flex-col gap-1.5", className)}>
      <LabelRow htmlFor={id} label={label} restore={restore} ai={ai} className="text-sm" />
      {children}
      {hint ? (
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      ) : null}
      {error ? (
        <p id={`${id}-error`} role="alert" className="text-xs text-danger">
          {error}
        </p>
      ) : null}
    </div>
  );
}
