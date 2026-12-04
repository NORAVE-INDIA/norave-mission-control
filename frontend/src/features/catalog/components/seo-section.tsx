"use client";

import { memo } from "react";
import { useFormContext, useWatch } from "react-hook-form";

import { SearchPreview } from "@/components/shared/search-preview";
import { SEO_DESCRIPTION_MAX, SEO_TITLE_MAX } from "@/lib/seo";

import type { ProductFormValues } from "../lib/product-form";
import { jumpToSection } from "../lib/use-active-section";
import { EditorSection } from "./editor-section";
import { FieldGroup } from "./field-group";
import { SeoAiButton, SeoAiNote, useSeoAi } from "./seo-ai";
import { TextAreaField, TextField } from "./form-fields";

/** Title and description for search results, with a live preview of what they look like. */
export const SeoSection = memo(function SeoSection({ productId, disabled }: { productId: string; disabled: boolean }) {
  const { control } = useFormContext<ProductFormValues>();
  const ai = useSeoAi({ kind: "products", id: productId }, disabled);
  const [seoTitle, seoDescription, name, description, slug] = useWatch({ control, name: ["seo_title", "seo_description", "name", "description", "slug"] });
  return (
    <EditorSection id="seo" title="SEO" description="How this product looks in search results." action={<SeoAiButton ai={ai} />}>
      <div className="grid gap-5">
        <SeoAiNote ai={ai} />
        {/* Held while a draft is being written, so nothing typed meanwhile is replaced by the answer. */}
        <FieldGroup disabled={disabled || ai.pending}>
          <TextField name="seo_title" label="SEO title" counter={SEO_TITLE_MAX} />
          <TextAreaField name="seo_description" label="SEO description" counter={SEO_DESCRIPTION_MAX} rows={3} />
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
            <span className="text-muted-foreground">Web address:</span>
            <code className="font-mono text-xs break-all text-foreground">{slug}</code>
            <a
              href="#section-basics"
              onClick={(e) => {
                e.preventDefault();
                jumpToSection("basics");
              }}
              className="inline-flex min-h-11 items-center text-foreground underline underline-offset-4 sm:min-h-8"
            >
              Change it in Basics
            </a>
          </div>
        </FieldGroup>
        <SearchPreview seoTitle={seoTitle} seoDescription={seoDescription} name={name} description={description} slug={slug} section="products" />
      </div>
    </EditorSection>
  );
});
