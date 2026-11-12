"use client";

import { useId, useState } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useSetAmazonSku } from "../api/hooks";
import type { AmazonSize } from "../api/schemas";

/** Set the SKU a size is listed under on Amazon, when it is not the same as ours. */
export function AmazonSkuDialog({ size, onClose }: { size: AmazonSize; onClose: () => void }) {
  const id = useId();
  const [value, setValue] = useState(size.amazon_sku);
  const save = useSetAmazonSku();
  const fieldError = save.error instanceof ApiError ? save.error.fields?.amazon_sku : undefined;
  return (
    <FormModal
      open
      onOpenChange={(o) => !o && !save.isPending && onClose()}
      title={`Amazon SKU for size ${size.size_label}`}
      description={`Leave it empty when Amazon uses our SKU, ${size.sku}. The next check uses the new SKU.`}
      submitLabel="Save"
      pending={save.isPending}
      error={save.error && !fieldError ? errorMessage(save.error) : null}
      onSubmit={() => save.mutate({ variantId: size.variant_id ?? "", sku: value.trim() }, { onSuccess: onClose })}
    >
      <FormField id={id} label="Amazon SKU" error={fieldError} hint="Letters, numbers, dots, dashes, slashes or underscores, up to 40.">
        <Input {...fieldProps(id, fieldError, true)} value={value} maxLength={40} autoComplete="off" spellCheck={false} disabled={save.isPending} onChange={(e) => setValue(e.target.value)} placeholder={size.sku} className="h-11 sm:h-9" />
      </FormField>
    </FormModal>
  );
}
