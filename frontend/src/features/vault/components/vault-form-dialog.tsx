"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useId } from "react";
import { useForm, useWatch } from "react-hook-form";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { PasswordInput } from "@/components/shared/password-input";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useCreateVaultItem, useUpdateVaultItem, type VaultWrite } from "../api/hooks";
import { DEFAULT_CATEGORY, createFormSchema, editFormSchema, type VaultFormValues, type VaultItem } from "../api/schemas";

type Props = {
  /** The item being edited, or nothing when adding. */
  item?: VaultItem;
  /** Categories already in use, offered as quick picks. */
  categories: readonly string[];
  onClose: () => void;
  onSaved: (message: string) => void;
};

/** What changed, so a PATCH only carries the fields the person touched. Empty value and notes keep what is saved, and ticking Remove saved notes sends null to clear them. */
export function changedFields(item: Pick<VaultItem, "name" | "category">, v: VaultFormValues): Partial<VaultWrite> {
  const out: Partial<VaultWrite> = {};
  if (v.name.trim() !== item.name) out.name = v.name.trim();
  if (v.category.trim() !== item.category) out.category = v.category.trim();
  if (v.value !== "") out.value = v.value;
  if (v.removeNotes) out.notes = null;
  else if (v.notes !== "") out.notes = v.notes;
  return out;
}

/** Add or edit a Vault item in the shared form modal. Mount it only while open, so it starts empty each time. */
export function VaultFormDialog({ item, categories, onClose, onSaved }: Props) {
  const editing = !!item;
  const create = useCreateVaultItem();
  const update = useUpdateVaultItem();
  const pending = create.isPending || update.isPending;
  const nameId = useId();
  const categoryId = useId();
  const valueId = useId();
  const notesId = useId();
  const {
    register,
    handleSubmit,
    setError,
    setValue,
    control,
    formState: { errors },
  } = useForm<VaultFormValues>({
    resolver: zodResolver(editing ? editFormSchema : createFormSchema),
    defaultValues: { name: item?.name ?? "", category: item?.category ?? DEFAULT_CATEGORY, value: "", notes: "", removeNotes: false },
  });
  const category = useWatch({ control, name: "category" });
  const removeNotes = useWatch({ control, name: "removeNotes" });
  const picks = [...new Set([DEFAULT_CATEGORY, ...categories])];

  const fail = (e: unknown) => {
    if (e instanceof ApiError && e.code === "NAME_TAKEN") setError("name", { message: "Something in the Vault already has that name." });
    else if (e instanceof ApiError && e.code === "VALUE_TOO_LARGE") setError("value", { message: "That is too long. The most is 8 KB." });
    else if (e instanceof ApiError && e.code === "VALIDATION" && e.fields) {
      let placed = false;
      for (const [k, msg] of Object.entries(e.fields)) {
        if (k === "name" || k === "category" || k === "value" || k === "notes") {
          setError(k, { message: msg });
          placed = true;
        }
      }
      if (!placed) setError("root", { message: e.message });
    } else setError("root", { message: errorMessage(e) });
  };

  const submit = handleSubmit((v) => {
    if (item) {
      const body = changedFields(item, v);
      if (Object.keys(body).length === 0) {
        onClose();
        return;
      }
      update.mutate(
        { id: item.id, ...body },
        {
          onSuccess: () => {
            onSaved(`${v.name.trim()} is saved.`);
            onClose();
          },
          onError: fail,
        },
      );
      return;
    }
    create.mutate(
      { name: v.name.trim(), category: v.category.trim(), value: v.value, ...(v.notes !== "" ? { notes: v.notes } : {}) },
      {
        onSuccess: () => {
          onSaved(`${v.name.trim()} is in the Vault.`);
          onClose();
        },
        onError: fail,
      },
    );
  });

  return (
    <FormModal
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      title={editing ? `Edit ${item.name}` : "Add to the Vault"}
      description={editing ? "Leave the value empty to keep the one that is saved. It is never shown here." : "The value is locked as soon as you save. It can only be shown again with a fresh code."}
      submitLabel={editing ? "Save changes" : "Save to the Vault"}
      savingLabel="Saving"
      pending={pending}
      error={errors.root?.message}
      onSubmit={() => void submit()}
    >
      <FormField id={nameId} label="Name" error={errors.name?.message}>
        <Input {...fieldProps(nameId, errors.name?.message)} {...register("name")} autoComplete="off" disabled={pending} className="h-11 text-base sm:h-9 sm:text-sm" autoFocus />
      </FormField>
      <FormField id={categoryId} label="Category" error={errors.category?.message}>
        <Input {...fieldProps(categoryId, errors.category?.message)} {...register("category")} autoComplete="off" disabled={pending} className="h-11 text-base sm:h-9 sm:text-sm" />
        <div role="group" aria-label="Categories in use" className="flex flex-wrap gap-1.5 pt-1">
          {picks.map((c) => (
            <Button
              key={c}
              type="button"
              variant={category.trim() === c ? "secondary" : "outline"}
              aria-pressed={category.trim() === c}
              disabled={pending}
              className="h-8 px-2.5 text-xs"
              onClick={() => setValue("category", c, { shouldValidate: true, shouldDirty: true })}
            >
              {c}
            </Button>
          ))}
        </div>
      </FormField>
      <FormField
        id={valueId}
        label={editing ? "New value" : "Value"}
        error={errors.value?.message}
        hint={editing ? "Leave empty to keep the saved value." : undefined}
      >
        <PasswordInput
          {...fieldProps(valueId, errors.value?.message, editing)}
          {...register("value")}
          autoComplete="new-password"
          autoCapitalize="none"
          spellCheck={false}
          disabled={pending}
          className="h-11 font-mono text-base sm:h-9 sm:text-sm"
        />
      </FormField>
      <FormField
        id={notesId}
        label="Notes (optional)"
        error={errors.notes?.message}
        hint={editing ? (item.has_notes ? "Notes are saved. Type new notes to replace them." : "Add notes if they help.") : "Where it came from, what it is for. Locked like the value."}
      >
        <Textarea {...fieldProps(notesId, errors.notes?.message, true)} {...register("notes")} rows={3} autoComplete="off" disabled={pending || removeNotes} className="text-base sm:text-sm" />
        {editing && item.has_notes ? (
          <label className="flex min-h-11 items-center gap-2 text-sm text-foreground sm:min-h-8">
            <input type="checkbox" {...register("removeNotes")} disabled={pending} className="size-4 accent-foreground" />
            Remove saved notes
          </label>
        ) : null}
      </FormField>
    </FormModal>
  );
}
