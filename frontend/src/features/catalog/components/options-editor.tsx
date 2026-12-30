"use client";

import { useId, useMemo, useState } from "react";

import { TagInput } from "@/components/shared/tag-input";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useGenerateVariants } from "../api/variant-hooks";
import type { Product } from "../api/schemas";
import { combinations, comboKey, skuProblem, suggestSku } from "../lib/sku";
import { FieldGroup } from "./field-group";
import { SizesFromChart } from "./sizes-from-chart";
import { VariantPreview, type PreviewRowData } from "./variant-preview";

const RULES = { max: 12, maxLength: 30 };
const key = (size: string, colour: string) => `${size.toLowerCase()}|${colour.toLowerCase()}`;

type Props = { product: Product; disabled: boolean; onDone: (message: string) => void };

/**
 * Pick Size and Colour values, see exactly which variants and SKUs will be made, and create them.
 * Creating twice is safe: the server only makes the ones that are missing.
 */
export function OptionsEditor({ product, disabled, onDone }: Props) {
  const sizeId = useId();
  const colourId = useId();
  const generate = useGenerateVariants(product.id);
  const [sizeOn, setSizeOn] = useState(product.uses_size || product.options.sizes.length > 0);
  const [colourOn, setColourOn] = useState(product.uses_colour || product.options.colours.length > 0);
  const [sizes, setSizes] = useState<string[]>(product.options.sizes);
  const [colours, setColours] = useState<string[]>(product.options.colours);
  // SKUs the person typed over the suggestion, and problems the server reported, by combination.
  const [edits, setEdits] = useState<Record<string, string>>({});
  const [serverErrors, setServerErrors] = useState<Record<string, string>>({});
  const [problem, setProblem] = useState<string | null>(null);

  const prefix = product.sku_prefix ?? "";
  const activeKeys = useMemo(() => new Set(product.variants.filter((v) => v.status === "active").map((v) => key(v.size ?? "", v.colour ?? ""))), [product.variants]);
  const archived = useMemo(() => new Map(product.variants.filter((v) => v.status === "archived").map((v) => [key(v.size ?? "", v.colour ?? ""), v.sku])), [product.variants]);

  const combos = combinations(sizeOn ? sizes : [], colourOn ? colours : []);
  const fresh = combos.filter((c) => !activeKeys.has(key(c.size, c.colour)));
  const rows: PreviewRowData[] = fresh.map((combo) => {
    const k = comboKey(combo);
    const back = archived.get(key(combo.size, combo.colour));
    if (back) return { combo, sku: back, restore: true };
    const sku = edits[k] ?? suggestSku(prefix, combo.size, combo.colour) ?? "";
    return { combo, sku, serverError: serverErrors[sku.toUpperCase()] };
  });
  // The SKUs already taken. An archived variant that comes back is in the preview, so it is not "taken" by someone else.
  const restoring = new Set(rows.filter((r) => r.restore).map((r) => r.sku));
  const used = product.variants.map((v) => v.sku).filter((sku) => !restoring.has(sku));
  const invalid = rows.some((r) => !r.restore && (r.serverError || skuProblem(r.sku, [...used, ...rows.filter((x) => x !== r).map((x) => x.sku)]) !== null));
  const alreadyThere = combos.length - fresh.length;

  const create = () => {
    setProblem(null);
    setServerErrors({});
    generate.mutate(
      { sizes: sizeOn ? sizes : [], colours: colourOn ? colours : [], skus: Object.fromEntries(rows.filter((r) => !r.restore).map((r) => [comboKey(r.combo), r.sku])) },
      {
        onSuccess: (out) => {
          setEdits({});
          onDone(out.created.length === 0 ? "Nothing new to create. Those variants already exist." : `${out.created.length} ${out.created.length === 1 ? "variant" : "variants"} created.`);
        },
        onError: (e) => {
          if (e instanceof ApiError && e.code === "SKU_TAKEN" && e.fields?.sku) setServerErrors({ [e.fields.sku.toUpperCase()]: "That SKU is already used by another variant. SKUs are never reused." });
          else setProblem(errorMessage(e));
        },
      },
    );
  };

  return (
    <FieldGroup disabled={disabled || generate.isPending}>
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div className="flex flex-col gap-2">
          <div className="flex min-h-11 items-center gap-2 sm:min-h-9">
            <Checkbox id={`${sizeId}-on`} checked={sizeOn} onCheckedChange={(c) => setSizeOn(c === true)} />
            <Label htmlFor={`${sizeId}-on`}>Has sizes</Label>
          </div>
          {sizeOn ? (
            <>
              <TagInput id={sizeId} noun="size" values={sizes} onChange={setSizes} rules={RULES} placeholder="Type a size, press Enter" />
              <SizesFromChart madeFor={product.made_for} sizes={sizes} rules={RULES} disabled={disabled || generate.isPending} onSizes={setSizes} />
              {product.made_for === "everyone" ? <p className="text-xs text-pretty text-muted-foreground">Men and women choose from this one list, so put both of their sizes in it.</p> : null}
            </>
          ) : null}
        </div>
        <div className="flex flex-col gap-2">
          <div className="flex min-h-11 items-center gap-2 sm:min-h-9">
            <Checkbox id={`${colourId}-on`} checked={colourOn} onCheckedChange={(c) => setColourOn(c === true)} />
            <Label htmlFor={`${colourId}-on`}>Has colours</Label>
          </div>
          {colourOn ? <TagInput id={colourId} noun="colour" values={colours} onChange={setColours} rules={RULES} placeholder="Type a colour, press Enter" /> : null}
        </div>
      </div>

      {!sizeOn && !colourOn && product.variants.length === 0 ? <p className="text-sm text-muted-foreground">With no sizes or colours the product gets one variant, like a wallet.</p> : null}
      {prefix === "" && rows.length > 0 ? <p className="text-sm text-muted-foreground">Save a SKU prefix in Basics to get suggested SKUs, or type each SKU below.</p> : null}

      {rows.length > 0 ? (
        <div className="grid gap-3">
          <p className="text-sm font-medium text-foreground">{rows.length === 1 ? "1 variant will be created" : `${rows.length} variants will be created`}</p>
          <VariantPreview rows={rows} used={used} disabled={disabled || generate.isPending} onSku={(k, sku) => { setEdits((e) => ({ ...e, [k]: sku })); setServerErrors({}); }} />
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">{alreadyThere > 0 ? "Every combination already exists." : "Add sizes or colours to see the variants."}</p>
      )}
      {alreadyThere > 0 && rows.length > 0 ? <p className="text-xs text-muted-foreground">{alreadyThere} already {alreadyThere === 1 ? "exists" : "exist"} and will be left as they are.</p> : null}
      {problem ? (
        <p role="alert" className="text-sm text-danger">
          {problem}
        </p>
      ) : null}
      <div>
        <Button type="button" className="h-11 w-full px-5 sm:h-9 sm:w-auto" disabled={rows.length === 0 || invalid || disabled || generate.isPending} onClick={create}>
          {generate.isPending ? "Creating" : rows.length === 1 ? "Create variant" : "Create variants"}
        </Button>
      </div>
    </FieldGroup>
  );
}
