"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useRouter } from "next/navigation";
import { useId } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useCreateCollection } from "../api/collection-hooks";

const schema = z.object({ name: z.string().trim().min(1, "Give the collection a name.").max(100, "Keep the name to 100 characters.") });
type Values = z.infer<typeof schema>;

type Props = { open: boolean; onOpenChange: (open: boolean) => void };

/** Just a name. The new collection opens in its editor, as a draft. */
export function NewCollectionDialog({ open, onOpenChange }: Props) {
  return open ? <Body onOpenChange={onOpenChange} /> : null;
}

function Body({ onOpenChange }: Omit<Props, "open">) {
  const router = useRouter();
  const id = useId();
  const create = useCreateCollection();
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<Values>({ resolver: zodResolver(schema), defaultValues: { name: "" } });

  const submit = handleSubmit((v) =>
    create.mutate(v.name, {
      onSuccess: (c) => {
        onOpenChange(false);
        router.push(`/collections/${c.id}`);
      },
      onError: (e) => {
        if (e instanceof ApiError && e.fields?.name) setError("name", { message: e.fields.name });
        else setError("root", { message: errorMessage(e) });
      },
    }),
  );

  return (
    <FormModal open onOpenChange={onOpenChange} title="New collection" description="A group of products, like Hats or Gifts. It starts as a draft." submitLabel="Create collection" savingLabel="Creating" pending={create.isPending} error={errors.root?.message} onSubmit={() => void submit()}>
      <FormField id={id} label="Name" error={errors.name?.message}>
        <Input {...fieldProps(id, errors.name?.message)} {...register("name")} autoComplete="off" autoFocus disabled={create.isPending} className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
    </FormModal>
  );
}
