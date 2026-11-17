"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useRouter } from "next/navigation";
import { useId, useState } from "react";
import { Controller, useForm } from "react-hook-form";
import { z } from "zod";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useCreateProduct } from "../api/hooks";
import { AddSubBrandDialog } from "./add-sub-brand-dialog";
import { SubBrandField } from "./sub-brand-field";

const schema = z.object({
  name: z.string().trim().min(1, "Give the product a name.").max(200, "Keep the name to 200 characters."),
  sku_prefix: z.string().trim().refine((v) => v === "" || /^[A-Z0-9][A-Z0-9-]{1,19}$/.test(v), "Use capital letters, numbers and hyphens, 2 to 20 characters, like NRV-HAT."),
  sub_brand_id: z.string(),
});
type Values = z.infer<typeof schema>;

type Props = { open: boolean; onOpenChange: (open: boolean) => void };

/** Name, optional SKU prefix and sub brand. On success the new draft opens in the editor. */
export function NewProductDialog({ open, onOpenChange }: Props) {
  return open ? <Body onOpenChange={onOpenChange} /> : null;
}

function Body({ onOpenChange }: Omit<Props, "open">) {
  const router = useRouter();
  const nameId = useId();
  const prefixId = useId();
  const create = useCreateProduct();
  const [addingBrand, setAddingBrand] = useState(false);
  const {
    register,
    control,
    handleSubmit,
    setError,
    setValue,
    formState: { errors },
  } = useForm<Values>({ resolver: zodResolver(schema), defaultValues: { name: "", sku_prefix: "", sub_brand_id: "" } });

  const submit = handleSubmit((v) =>
    create.mutate(
      { name: v.name, ...(v.sku_prefix ? { sku_prefix: v.sku_prefix } : {}), ...(v.sub_brand_id ? { sub_brand_id: v.sub_brand_id } : {}) },
      {
        onSuccess: (p) => {
          onOpenChange(false);
          router.push(`/products/${p.id}`);
        },
        onError: (e) => {
          const fields = e instanceof ApiError ? e.fields : undefined;
          if (fields?.name) setError("name", { message: fields.name });
          else if (fields?.sku_prefix) setError("sku_prefix", { message: fields.sku_prefix });
          else setError("root", { message: errorMessage(e) });
        },
      },
    ),
  );

  return (
    <>
      <FormModal open onOpenChange={onOpenChange} title="New product" description="It starts as a draft. Add images, variants, prices and the rest on the next page." submitLabel="Create product" savingLabel="Creating" pending={create.isPending} error={errors.root?.message} onSubmit={() => void submit()}>
        <FormField id={nameId} label="Name" error={errors.name?.message}>
          <Input {...fieldProps(nameId, errors.name?.message)} {...register("name")} autoComplete="off" autoFocus disabled={create.isPending} className="h-11 text-base sm:h-9 sm:text-sm" />
        </FormField>
        <FormField id={prefixId} label="SKU prefix (optional)" error={errors.sku_prefix?.message} hint="For example NRV-HAT, used to make SKUs">
          <Controller control={control} name="sku_prefix" render={({ field }) => <Input {...fieldProps(prefixId, errors.sku_prefix?.message, true)} ref={field.ref} value={field.value} onBlur={field.onBlur} onChange={(e) => field.onChange(e.target.value.toUpperCase())} autoComplete="off" disabled={create.isPending} className="h-11 text-base sm:h-9 sm:text-sm" />} />
        </FormField>
        <Controller control={control} name="sub_brand_id" render={({ field }) => <SubBrandField value={field.value} onChange={field.onChange} onAdd={() => setAddingBrand(true)} disabled={create.isPending} error={errors.sub_brand_id?.message} />} />
      </FormModal>
      <AddSubBrandDialog open={addingBrand} onOpenChange={setAddingBrand} onAdded={(id) => setValue("sub_brand_id", id, { shouldDirty: true })} />
    </>
  );
}
