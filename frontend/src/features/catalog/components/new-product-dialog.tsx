"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { Check } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useRouter } from "next/navigation";
import { useId, useState } from "react";
import { Controller, useForm } from "react-hook-form";
import { z } from "zod";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { Reveal } from "@/components/shared/reveal";
import { Input } from "@/components/ui/input";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { ApiError, errorMessage } from "@/lib/api/client";
import { duration, ease } from "@/lib/motion";
import { cn } from "@/lib/utils";

import { useCollections } from "../api/collection-hooks";
import type { CollectionSummary } from "../api/collection-schemas";
import { useCreateProduct } from "../api/hooks";
import type { MadeFor } from "../lib/made-for";
import type { SellState } from "../lib/sell-state";
import { AddSubBrandDialog } from "./add-sub-brand-dialog";
import { MadeForChoice } from "./made-for-choice";
import { SellStateChoice } from "./sell-state-choice";
import { SubBrandField } from "./sub-brand-field";

const schema = z.object({
  name: z.string().trim().min(1, "Give the product a name.").max(200, "Keep the name to 200 characters."),
  sku_prefix: z.string().trim().refine((v) => v === "" || /^[A-Z0-9][A-Z0-9-]{1,19}$/.test(v), "Use capital letters, numbers and hyphens, 2 to 20 characters, like NRV-HAT."),
  sub_brand_id: z.string(),
});
type Values = z.infer<typeof schema>;

type Props = { open: boolean; onOpenChange: (open: boolean) => void };

const STEPS = ["name", "for", "category", "sold"] as const;
type Step = (typeof STEPS)[number];
const TITLES: Record<Step, string> = { name: "Name it", for: "Who it is for", category: "Put it in a category", sold: "How it is sold" };

/**
 * A new product in four short steps (E2e, H9): its name, whose store it shows in, its categories, and how it is sold.
 * Who it is for has no choice on at first, so a piece never lands in the men's store only because nobody was asked. It lands in its
 * categories at once and opens in the editor, where the tiles and Readiness say what is left (photos, sizes, prices).
 */
export function NewProductDialog({ open, onOpenChange }: Props) {
  return open ? <Body onOpenChange={onOpenChange} /> : null;
}

function Body({ onOpenChange }: Omit<Props, "open">) {
  const router = useRouter();
  const nameId = useId();
  const prefixId = useId();
  const forErrorId = useId();
  const create = useCreateProduct();
  const reduce = useReducedMotion();
  const [addingBrand, setAddingBrand] = useState(false);
  const [step, setStep] = useState<Step>("name");
  const [picked, setPicked] = useState<string[]>([]);
  const [madeFor, setMadeFor] = useState<MadeFor | "">("");
  const [unsaid, setUnsaid] = useState(false);
  const [sell, setSell] = useState<SellState>("notify");
  // Made, but a later part was refused: the next tap opens it to finish there.
  const [made, setMade] = useState<{ id: string; problem: string } | null>(null);
  const {
    register,
    control,
    handleSubmit,
    setError,
    setValue,
    formState: { errors },
  } = useForm<Values>({ resolver: zodResolver(schema), defaultValues: { name: "", sku_prefix: "", sub_brand_id: "" } });
  const cats = useCollections("live", "");
  const usable = (cats.data?.items ?? []).filter((c) => c.status !== "archived");
  const at = STEPS.indexOf(step);
  const open = (id: string) => {
    onOpenChange(false);
    router.push(`/products/${id}`);
  };

  const make = handleSubmit((v) =>
    create.mutate(
      { name: v.name, ...(v.sku_prefix ? { sku_prefix: v.sku_prefix } : {}), ...(v.sub_brand_id ? { sub_brand_id: v.sub_brand_id } : {}), categories: picked, sell_state: sell, made_for: madeFor },
      {
        onSuccess: ({ product, missed }) => {
          if (missed.length === 0) return open(product.id);
          const names = missed.map((m) => (m === "sell_state" ? "how it is sold" : m === "made_for" ? "who it is for" : (usable.find((c) => c.id === m)?.name ?? "a category")));
          setMade({ id: product.id, problem: `It was made, but ${names.join(" and ")} did not change. Open it to finish there.` });
        },
        onError: (e) => {
          const fields = e instanceof ApiError ? e.fields : undefined;
          setStep("name");
          if (fields?.name) setError("name", { message: fields.name });
          else if (fields?.sku_prefix) setError("sku_prefix", { message: fields.sku_prefix });
          else setError("root", { message: errorMessage(e) });
        },
      },
    ),
  );
  const next = () => {
    if (made) return open(made.id);
    if (step === "name") return void handleSubmit(() => setStep("for"))();
    if (step === "for") return madeFor ? setStep("category") : setUnsaid(true);
    if (step === "category") return setStep("sold");
    void make();
  };
  const toggle = (id: string) => setPicked((p) => (p.includes(id) ? p.filter((x) => x !== id) : [...p, id]));

  return (
    <>
      <FormModal
        open
        onOpenChange={onOpenChange}
        title="New product"
        description={`Step ${at + 1} of ${STEPS.length}: ${TITLES[step]}`}
        submitLabel={made ? "Open the product" : step === "sold" ? "Create product" : "Next"}
        savingLabel="Creating"
        pending={create.isPending}
        error={made?.problem ?? errors.root?.message}
        onBack={at > 0 && !made ? () => setStep(STEPS[at - 1]) : undefined}
        onSubmit={next}
      >
        <AnimatePresence mode="wait" initial={false}>
          <motion.div key={step} initial={reduce ? { opacity: 0 } : { opacity: 0, x: 12 }} animate={{ opacity: 1, x: 0 }} exit={reduce ? { opacity: 0 } : { opacity: 0, x: -12 }} transition={{ duration: duration.fast, ease }} className="grid gap-4">
            {step === "name" ? (
              <>
                <FormField id={nameId} label="Name" error={errors.name?.message}>
                  <Input {...fieldProps(nameId, errors.name?.message)} {...register("name")} autoComplete="off" autoFocus className="h-11 text-base sm:h-9 sm:text-sm" />
                </FormField>
                <FormField id={prefixId} label="SKU prefix (optional)" error={errors.sku_prefix?.message} hint="For example NRV-HAT, used to make SKUs">
                  <Controller control={control} name="sku_prefix" render={({ field }) => <Input {...fieldProps(prefixId, errors.sku_prefix?.message, true)} ref={field.ref} value={field.value} onBlur={field.onBlur} onChange={(e) => field.onChange(e.target.value.toUpperCase())} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />} />
                </FormField>
                <Controller control={control} name="sub_brand_id" render={({ field }) => <SubBrandField value={field.value} onChange={field.onChange} onAdd={() => setAddingBrand(true)} error={errors.sub_brand_id?.message} />} />
              </>
            ) : step === "for" ? (
              <>
                <MadeForChoice
                  explain
                  value={madeFor}
                  describedBy={unsaid ? forErrorId : undefined}
                  onChange={(v) => {
                    setMadeFor(v);
                    setUnsaid(false);
                  }}
                />
                <Reveal show={unsaid}>
                  <p id={forErrorId} role="alert" className="text-sm text-danger">
                    Choose who it is for.
                  </p>
                </Reveal>
                <p className="text-sm text-muted-foreground">Different sizes for men and women? Choose one now. Its page then makes the other one for you.</p>
              </>
            ) : step === "category" ? (
              <CategoryPick items={usable} loading={cats.isPending} failed={cats.isError} picked={picked} onToggle={toggle} />
            ) : (
              <>
                <SellStateChoice value={sell} onChange={setSell} disabled={create.isPending || !!made} stacked />
                <p className="text-sm text-muted-foreground">It starts as a draft. Photos, sizes and prices come next, on its page.</p>
              </>
            )}
          </motion.div>
        </AnimatePresence>
      </FormModal>
      <AddSubBrandDialog open={addingBrand} onOpenChange={setAddingBrand} onAdded={(id) => setValue("sub_brand_id", id, { shouldDirty: true })} />
    </>
  );
}

type PickProps = { items: CollectionSummary[]; loading: boolean; failed: boolean; picked: string[]; onToggle: (id: string) => void };

/** Every category as a button that stays pressed when chosen; several may be chosen, none is fine. */
function CategoryPick({ items, loading, failed, picked, onToggle }: PickProps) {
  if (loading)
    return (
      <div aria-busy aria-label="Loading the categories" className="grid gap-2">
        {[0, 1, 2].map((i) => (
          <Skeleton key={i} className={cn("h-11", skeletonWidth(i))} />
        ))}
      </div>
    );
  if (failed) return <p role="alert" className="text-sm text-danger">The categories did not load. Go on, and add it to one on its page.</p>;
  if (items.length === 0) return <p className="text-sm text-muted-foreground">No categories yet. Go on, and add it to one from its page once Collections has some.</p>;
  return (
    <div className="grid gap-2">
      <p className="text-sm text-muted-foreground">Choose one or more, so shoppers find it there. A live category shows it once the category is published.</p>
      <ul aria-label="Categories" className="-mx-1 grid max-h-[min(20rem,45dvh)] gap-1 overflow-y-auto overscroll-contain px-1">
        {items.map((c) => {
          const on = picked.includes(c.id);
          return (
            <li key={c.id}>
              <button type="button" aria-pressed={on} onClick={() => onToggle(c.id)} className={cn("flex min-h-11 w-full items-center gap-3 border px-3 py-2 text-left text-sm outline-none transition-colors duration-150 focus-visible:ring-2 focus-visible:ring-ring", on ? "border-foreground text-foreground" : "border-border text-muted-foreground hover:text-foreground")}>
                <span className={cn("flex size-4 shrink-0 items-center justify-center border transition-colors duration-150", on ? "border-foreground bg-foreground text-background" : "border-border-strong")}>
                  <Check aria-hidden strokeWidth={2} className={cn("size-3 transition-[opacity,transform] duration-150", on ? "scale-100 opacity-100" : "scale-75 opacity-0")} />
                </span>
                <span className="min-w-0 flex-1 truncate">{c.name}</span>
                {c.status === "draft" ? <span className="shrink-0 text-xs text-muted-foreground">Not on the store yet</span> : null}
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
