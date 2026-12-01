"use client";

import { useEffect, useId, useRef } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { MaskedHint } from "@/components/shared/masked-hint";
import { PasswordInput } from "@/components/shared/password-input";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

import type { IntegrationField } from "../api/schemas";

type PublicProps = { field: IntegrationField; value: string; onChange: (v: string) => void; disabled: boolean; error?: string };

/** A setting that is not secret, shown in full and editable. */
/** The label, with "(optional)" for a setting that may stay empty. */
function fieldLabel(field: IntegrationField): string {
  return field.optional ? `${field.label} (optional)` : field.label;
}

export function PublicField({ field, value, onChange, disabled, error }: PublicProps) {
  const id = useId();
  return (
    <FormField id={id} label={fieldLabel(field)} error={error}>
      <Input
        {...fieldProps(id, error)}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        disabled={disabled}
        type={field.email ? "email" : "text"}
        inputMode={field.email ? "email" : undefined}
        autoComplete={field.email ? "email" : "off"}
        autoCapitalize="none"
        spellCheck={false}
        className="h-11 font-mono text-base sm:h-9 sm:text-sm"
      />
    </FormField>
  );
}

type SecretProps = {
  field: IntegrationField;
  value: string;
  replacing: boolean;
  onChange: (v: string) => void;
  onReplace: (on: boolean) => void;
  disabled: boolean;
  /** Whether the person may replace it at all. */
  canEdit: boolean;
  error?: string;
};

/** A secret setting: masked with Set or Not set. Replace opens an empty box, and empty keeps the saved one. */
export function SecretField({ field, value, replacing, onChange, onReplace, disabled, canEdit, error }: SecretProps) {
  const id = useId();
  const replaceRef = useRef<HTMLButtonElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const wasReplacing = useRef(replacing);
  const want = useRef<"input" | "button" | null>(null);
  // Replace opens the box, so focus goes to the new input. Keep current or a save closes it, so focus
  // goes back to Replace. A disabled control cannot take focus, so it waits until it is enabled again.
  useEffect(() => {
    if (wasReplacing.current !== replacing) {
      want.current = replacing ? "input" : "button";
      wasReplacing.current = replacing;
    }
    if (!want.current) return;
    const target = want.current === "input" ? inputRef.current : replaceRef.current;
    if (!target || target.disabled) return;
    target.focus();
    want.current = null;
  });
  if ((field.set && !replacing) || !canEdit) {
    return (
      <div className="flex flex-col gap-1.5">
        <span className="text-sm text-foreground">{fieldLabel(field)}</span>
        <div className="flex items-center justify-between gap-3 border border-border px-3 py-2 sm:min-h-9">
          <span className="flex min-w-0 items-center gap-3">
            {field.set ? (
              <>
                <MaskedHint hint={field.hint} />
                <span className="text-xs text-foreground">Set</span>
              </>
            ) : (
              <span className="text-xs text-muted-foreground">Not set</span>
            )}
          </span>
          {canEdit && field.set ? (
            <Button ref={replaceRef} type="button" variant="ghost" className="-my-1 h-11 px-3 sm:h-8" disabled={disabled} onClick={() => onReplace(true)}>
              Replace
            </Button>
          ) : null}
        </div>
        {error ? (
          <p role="alert" className="text-xs text-danger">
            {error}
          </p>
        ) : null}
      </div>
    );
  }
  return (
    <FormField id={id} label={field.set ? `New ${field.label.toLowerCase()}` : fieldLabel(field)} error={error} hint={field.set ? undefined : "Not set yet. It is locked in the Vault when you save."}>
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <PasswordInput
            ref={inputRef}
            {...fieldProps(id, error, !field.set)}
            value={value}
            onChange={(e) => onChange(e.target.value)}
            disabled={disabled}
            autoComplete="new-password"
            autoCapitalize="none"
            spellCheck={false}
            className="h-11 font-mono text-base sm:h-9 sm:text-sm"
          />
        </div>
        {field.set ? (
          <Button
            type="button"
            variant="ghost"
            className="h-11 px-3 sm:h-9"
            disabled={disabled}
            onClick={() => {
              onChange("");
              onReplace(false);
            }}
          >
            Keep current
          </Button>
        ) : null}
      </div>
    </FormField>
  );
}
