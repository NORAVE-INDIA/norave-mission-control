"use client";

import { ExternalLink, Link2Off } from "lucide-react";
import { memo } from "react";
import { useFormContext, useWatch } from "react-hook-form";

import { buttonVariants } from "@/components/ui/button";
import { AmazonCheckLink } from "@/features/amazon/components/amazon-check-link";
import { cn } from "@/lib/utils";

import { amazonUrl, parseAsin } from "../lib/asin";
import type { ProductFormValues } from "../lib/product-form";
import { EditorSection } from "./editor-section";
import { FieldGroup } from "./field-group";
import { TextField } from "./form-fields";

/** The Amazon code, with the "Buy on Amazon" link it will make. A pasted amazon.in link is read for its code. */
export const AmazonSection = memo(function AmazonSection({ productId, disabled }: { productId: string; disabled: boolean }) {
  const { control } = useFormContext<ProductFormValues>();
  const typed = useWatch({ control, name: "amazon_asin" });
  const asin = parseAsin(typed);
  return (
    <EditorSection id="amazon" title="Amazon" description="Link this product to its Amazon listing so the store can send people there.">
      <div className="grid gap-4">
        <FieldGroup disabled={disabled}>
          <TextField name="amazon_asin" label="ASIN or amazon.in link" hint="Paste the 10 character ASIN or the product link." />
        </FieldGroup>
        {asin ? (
          <div className="flex flex-wrap items-center gap-3">
            <a href={amazonUrl(asin)} target="_blank" rel="noopener noreferrer" className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4 sm:h-9")}>
              Buy on Amazon
              <ExternalLink aria-hidden strokeWidth={1.5} />
            </a>
            <span className="text-xs break-all text-muted-foreground">ASIN {asin}. Opens in a new tab.</span>
          </div>
        ) : (
          <p className="flex items-center gap-2 text-sm text-muted-foreground">
            <Link2Off aria-hidden strokeWidth={1.5} className="size-4" />
            Not linked
          </p>
        )}
        <AmazonCheckLink productId={productId} />
      </div>
    </EditorSection>
  );
});
