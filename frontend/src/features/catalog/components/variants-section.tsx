"use client";

import { memo } from "react";

import { useTransientMessage } from "@/hooks/use-transient-message";

import type { Product } from "../api/schemas";
import { EditorSection } from "./editor-section";
import { OptionsEditor } from "./options-editor";
import { VariantsList } from "./variants-list";

/** Size and colour options, the variants made from them, and their order, low stock number and archiving. */
export const VariantsSection = memo(function VariantsSection({ product, disabled }: { product: Product; disabled: boolean }) {
  const [notice, showNotice] = useTransientMessage(5000);
  return (
    <EditorSection id="variants" title="Options and variants" description="Sizes and colours become variants. Each variant has its own SKU, price and stock. Changes here save straight away.">
      <div className="grid grid-cols-1 gap-6">
        <OptionsEditor product={product} disabled={disabled} onDone={showNotice} />
        <p role="status" aria-live="polite" className={notice ? "text-sm text-foreground" : "sr-only"}>
          {notice}
        </p>
        <VariantsList product={product} disabled={disabled} />
      </div>
    </EditorSection>
  );
});
