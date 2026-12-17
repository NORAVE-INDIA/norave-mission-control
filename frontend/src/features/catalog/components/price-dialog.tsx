"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useId, useMemo } from "react";
import { Controller, useForm, useWatch } from "react-hook-form";

import { DateTimeField } from "@/components/shared/date-time-field";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { PriceInput } from "@/components/shared/price-input";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";

import type { Product } from "../api/schemas";
import { useSetPrice } from "../api/variant-hooks";
import { useRequestKey } from "../lib/request-key";
import { NOTE_MAX, SWITCH_NOTE, discountPercent, inBandEdge, priceFormSchema, type PriceFormValues, type PriceKind } from "../lib/price-rules";
import { FieldGroup } from "./field-group";
import { VariantChooser } from "./variant-chooser";

/** Which input an error code belongs to. Anything else is shown above the buttons. */
const CODE_FIELD: Record<string, keyof PriceFormValues> = {
  PRICE_ABOVE_MRP: "price",
  SALE_NOT_BELOW_PRICE: "price",
  PRICE_TOO_HIGH: "price",
  PRICE_IN_PAST: "startsAt",
};

const TEXT: Record<PriceKind, { title: string; description: string; submit: string }> = {
  regular: { title: "Set price", description: "The regular price and MRP, from now or from a date you pick.", submit: "Set price" },
  sale: { title: "Start a sale", description: "A lower price for a limited time. The MRP stays the same.", submit: "Start sale" },
};

type Props = { product: Product; kind: PriceKind | null; onClose: () => void; onDone: (message: string) => void };

/** Set price and Start a sale are one dialog with a few differences, in the TEXT table above and the rules in price-rules. */
export function PriceDialog({ product, kind, onClose, onDone }: Props) {
  return kind ? <Body product={product} kind={kind} onClose={onClose} onDone={onDone} /> : null;
}

function Body({ product, kind, onClose, onDone }: Omit<Props, "kind"> & { kind: PriceKind }) {
  const noteId = useId();
  const priceId = useId();
  const mrpId = useId();
  const startsId = useId();
  const endsId = useId();
  // The same request keeps its key, so pressing Save twice or retrying never writes two prices. A changed request gets a new one.
  const keyFor = useRequestKey();
  const set = useSetPrice(product.id);
  const variants = useMemo(() => product.variants.filter((v) => v.status === "active"), [product.variants]);
  const only = variants.length === 1 ? variants[0] : null;
  const resolver = useMemo(() => zodResolver(priceFormSchema(kind)), [kind]);
  const {
    control,
    handleSubmit,
    setError,
    register,
    formState: { errors },
  } = useForm<PriceFormValues>({
    resolver,
    defaultValues: {
      price: null,
      mrp: kind === "regular" ? (only?.price?.mrp_paise ?? null) : null,
      startsNow: true,
      startsAt: "",
      endsAt: "",
      note: "",
      variantIds: variants.map((v) => v.id),
    },
  });
  const v = useWatch({ control });
  const picked = variants.filter((x) => v.variantIds?.includes(x.id));
  const regulars = new Set(picked.map((x) => (x.price?.kind === "regular" ? x.price.price_paise : null)));
  const regularNow = regulars.size === 1 ? ([...regulars][0] ?? null) : null;
  const percent = kind === "sale" ? discountPercent(v.price ?? null, regularNow) : null;
  const saleTooHigh = kind === "sale" && v.price != null && picked.some((x) => x.price?.kind === "regular" && v.price != null && v.price >= x.price.price_paise);
  const aboveMrp = kind === "regular" && v.price != null && v.mrp != null && v.price > v.mrp;
  const edge = inBandEdge(v.price ?? null, product.gst_band_limit_paise, product.gst_rate_percent, product.gst_over_rate_percent);

  const submit = handleSubmit((values) => {
    const body = {
      variant_ids: values.variantIds,
      kind,
      price_paise: values.price ?? 0,
      ...(kind === "regular" ? { mrp_paise: values.mrp ?? 0 } : { ends_at: values.endsAt }),
      starts_at: values.startsNow ? null : values.startsAt,
      ...(values.note.trim() ? { note: values.note.trim() } : {}),
    };
    set.mutate(
      { key: keyFor(body), ...body },
      {
        onSuccess: (out) => {
          onDone(`${kind === "regular" ? "Price set" : "Sale added"} for ${out.created.length} ${out.created.length === 1 ? "variant" : "variants"}. ${product.status !== "active" ? "Takes effect when you publish." : values.startsNow ? "Live on the store now." : `Switches on at the chosen time, ${SWITCH_NOTE}.`}`);
          onClose();
        },
        onError: (e) => {
          const field = e instanceof ApiError ? CODE_FIELD[e.code] : undefined;
          if (field) setError(field, { message: errorMessage(e) });
          else setError("root", { message: errorMessage(e) });
        },
      },
    );
  });

  return (
    <FormModal open onOpenChange={(o) => !o && onClose()} title={TEXT[kind].title} description={TEXT[kind].description} submitLabel={TEXT[kind].submit} savingLabel="Saving" pending={set.isPending} error={errors.root?.message} onSubmit={() => void submit()}>
      <FieldGroup disabled={set.isPending}>
        {variants.length > 1 ? <Controller control={control} name="variantIds" render={({ field }) => <VariantChooser variants={variants} selected={field.value} onChange={field.onChange} error={errors.variantIds?.message} />} /> : null}
        <FormField id={priceId} label={kind === "sale" ? "Sale price" : "Price"} error={errors.price?.message}>
          <Controller control={control} name="price" render={({ field }) => <PriceInput {...fieldProps(priceId, errors.price?.message)} value={field.value} onChange={field.onChange} onBlur={field.onBlur} />} />
        </FormField>
        {kind === "regular" ? (
          <FormField id={mrpId} label="MRP" error={errors.mrp?.message} hint="The printed maximum retail price, with all taxes included.">
            <Controller control={control} name="mrp" render={({ field }) => <PriceInput {...fieldProps(mrpId, errors.mrp?.message, true)} value={field.value} onChange={field.onChange} onBlur={field.onBlur} />} />
          </FormField>
        ) : null}
        {kind === "sale" && regularNow !== null ? (
          <p className="text-sm text-muted-foreground tabular-nums" aria-live="polite">
            Compared with the regular price of {formatPaise(regularNow)}.{percent !== null ? ` That is ${percent}% off.` : ""}
          </p>
        ) : null}
        {saleTooHigh ? (
          <p role="alert" className="text-sm text-danger">
            The sale price must be below the regular price.
          </p>
        ) : null}
        {aboveMrp ? (
          <p role="alert" className="text-sm text-danger">
            The price cannot be above the MRP.
          </p>
        ) : null}
        {edge ? <p className="text-sm text-foreground">This price sits where the GST rate changes. Ask your CA to check it.</p> : null}

        <div className="grid gap-2">
          <div className="flex min-h-11 items-center gap-2 sm:min-h-9">
            <Controller control={control} name="startsNow" render={({ field }) => <Checkbox id="price-now" checked={field.value} onCheckedChange={(c) => field.onChange(c === true)} />} />
            <Label htmlFor="price-now">Starts now</Label>
          </div>
          {v.startsNow === false ? (
            <FormField id={startsId} label="Starts" error={errors.startsAt?.message}>
              <Controller control={control} name="startsAt" render={({ field }) => <DateTimeField id={startsId} label="Starts" value={field.value} onChange={field.onChange} invalid={!!errors.startsAt} describedBy={errors.startsAt ? `${startsId}-error` : undefined} />} />
            </FormField>
          ) : null}
        </div>
        {kind === "sale" ? (
          <FormField id={endsId} label="Ends" error={errors.endsAt?.message} hint="Shoppers see when the offer ends, and the regular price returns at that minute, in the bag and checkout too.">
            <Controller control={control} name="endsAt" render={({ field }) => <DateTimeField id={endsId} label="Ends" value={field.value} onChange={field.onChange} invalid={!!errors.endsAt} describedBy={fieldProps(endsId, errors.endsAt?.message, true)["aria-describedby"]} />} />
          </FormField>
        ) : null}
        <FormField id={noteId} label="Note (optional)" error={errors.note?.message} hint={`Why, for the history. Up to ${NOTE_MAX} characters.`}>
          <Input {...fieldProps(noteId, errors.note?.message, true)} {...register("note")} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
        </FormField>
        <p className="text-xs text-muted-foreground">{product.status === "active" ? `Switches on at the chosen time, ${SWITCH_NOTE}. A price that starts now is live at once.` : "Takes effect when you publish."}</p>
      </FieldGroup>
    </FormModal>
  );
}
