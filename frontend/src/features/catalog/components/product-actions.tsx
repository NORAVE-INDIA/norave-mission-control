"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { errorMessage } from "@/lib/api/client";

import { useDeleteProduct } from "../api/hooks";

type Props = { product: { id: string; name: string }; open: boolean; onOpenChange: (open: boolean) => void };

/** Delete a draft (it goes to the Trash and can come back). Its SKUs stay taken. */
export function DeleteProductDialog({ product, open, onOpenChange }: Props) {
  const router = useRouter();
  const del = useDeleteProduct();
  const [error, setError] = useState<string | null>(null);
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(o) => {
        if (!o) setError(null);
        onOpenChange(o);
      }}
      title={`Delete ${product.name}?`}
      description="It moves to the Trash and you can restore it. Its images are freed in the library. Its SKUs stay taken, so they are never reused."
      confirmLabel="Delete"
      pendingLabel="Deleting"
      pending={del.isPending}
      error={error}
      destructive
      onConfirm={() =>
        del.mutate(product.id, {
          onSuccess: () => {
            // This page stays alive behind the list, so Back must not find the question still open.
            onOpenChange(false);
            router.push("/products");
          },
          onError: (e) => setError(errorMessage(e)),
        })
      }
    />
  );
}
