"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useId } from "react";
import { useForm, useWatch } from "react-hook-form";
import { z } from "zod";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useCreateSubBrand } from "../api/hooks";

const schema = z.object({ name: z.string().trim().min(2, "Use at least 2 letters.").max(40, "Keep it to 40 characters.") });
type Values = z.infer<typeof schema>;

type Props = { open: boolean; onOpenChange: (open: boolean) => void; onAdded: (id: string) => void };

/** A new sub brand, for example Wallets (the store shows "Wallets by NORAVE"). Keep it outside any other form. */
export function AddSubBrandDialog({ open, onOpenChange, onAdded }: Props) {
  return open ? <Body onOpenChange={onOpenChange} onAdded={onAdded} /> : null;
}

function Body({ onOpenChange, onAdded }: Omit<Props, "open">) {
  const id = useId();
  const create = useCreateSubBrand();
  const {
    register,
    handleSubmit,
    setError,
    control,
    formState: { errors },
  } = useForm<Values>({ resolver: zodResolver(schema), defaultValues: { name: "" } });
  const name = useWatch({ control, name: "name" }).trim();

  const submit = handleSubmit((v) =>
    create.mutate(v.name, {
      onSuccess: (item) => {
        onAdded(item.id);
        onOpenChange(false);
      },
      onError: (e) => {
        if (e instanceof ApiError && e.code === "NAME_TAKEN") setError("name", { message: "There is already a sub brand with that name." });
        else setError("root", { message: errorMessage(e) });
      },
    }),
  );

  return (
    <FormModal open onOpenChange={onOpenChange} title="Add a sub brand" description="Sub brands group products, like Wallets or Hats." submitLabel="Add sub brand" savingLabel="Adding" pending={create.isPending} error={errors.root?.message} onSubmit={() => void submit()}>
      <FormField id={id} label="Name" error={errors.name?.message} hint={name ? `Shown as "${name} by NORAVE"` : "For example Wallets"}>
        <Input {...fieldProps(id, errors.name?.message, true)} {...register("name")} autoComplete="off" disabled={create.isPending} className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
    </FormModal>
  );
}
