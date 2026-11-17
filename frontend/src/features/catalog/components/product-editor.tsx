"use client";

import { Package } from "lucide-react";
import Link from "next/link";

import { EmptyState } from "@/components/shared/empty-state";
import { Button, buttonVariants } from "@/components/ui/button";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useProduct } from "../api/hooks";
import { EditorSkeleton } from "./editor-skeleton";
import { ProductEditorBody } from "./product-editor-body";

/** Loads one product and shows its editor, or a calm message when it is missing or did not load. */
export function ProductEditor({ id }: { id: string }) {
  const product = useProduct(id);
  if (product.isPending) return <EditorSkeleton />;
  if (product.isError) {
    const missing = product.error instanceof ApiError && product.error.status === 404;
    return (
      <div className="border border-border">
        <EmptyState
          icon={Package}
          title={missing ? "That product was not found" : "The product did not load"}
          text={missing ? "It may have been removed, or the link is wrong." : errorMessage(product.error)}
          action={
            missing ? (
              <Link href="/products" className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4 sm:h-9")}>
                Back to products
              </Link>
            ) : (
              <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void product.refetch()}>
                Try again
              </Button>
            )
          }
        />
      </div>
    );
  }
  // Keyed by id so moving to another product (after Duplicate) starts a clean form.
  return <ProductEditorBody key={product.data.id} product={product.data} />;
}
