"use client";

import { ArrowLeft, Check, LayoutGrid } from "lucide-react";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useCallback, useRef, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { DebouncedSearch } from "@/components/shared/debounced-search";
import { PageHeader } from "@/components/shared/page-header";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { type CodePerson, type DiscountCode, type PickSize, discountKeys, useDiscountCode, useDiscountPickable, useSaveDiscountCode } from "../api/discounts";
import { mailWords } from "../lib/discount";
import { useUnsavedGuard } from "../lib/unsaved-guard";
import { BLANK, type Draft, FIRST_SAVING, type Saving, type Who, draftBody, draftOf, sameForAll, setEach, toggleEach } from "../lib/discount-draft";
import { BoardSummary } from "./board-summary";
import { type Group, groupOf } from "./pick-sizes-dialog";
import { ProductSavingCard, fromPrice } from "./product-saving-card";
import { SavingsList } from "./savings-list";

/**
 * Code by product (owner, 9 Dec 2026: "create discount codes for each product on one screen"): every product as a
 * card; a tap puts it on the code with its own saving, a percent or rupees off each piece, and one code carries them
 * all. Opened with ?code= it changes a made code. Owners and admins make codes; everyone else sees it read only.
 */
export function CodeByProduct() {
  const id = useSearchParams().get("code") ?? "";
  const made = useDiscountCode(id);
  if (!id) return <Board code={null} />;
  if (made.error) {
    return (
      <>
        <Header />
        <p role="alert" className="text-sm text-danger">{errorMessage(made.error)}</p>
      </>
    );
  }
  if (!made.data) return <BoardSkeleton />;
  if (made.data.applies_to !== "each") return <NotEach code={made.data} />;
  return <Board key={made.data.id} code={made.data} />;
}

const ABOUT = "Tap a product and give it its own saving, a percent or rupees off each piece. One code carries them all.";

function Header({ title = "Code by product", description = ABOUT }: { title?: string; description?: string }) {
  return (
    <PageHeader
      title={title}
      description={description}
      action={
        <Link href="/discounts" className={buttonVariants({ variant: "outline", className: "h-11 gap-2 sm:h-9" })}>
            <ArrowLeft aria-hidden strokeWidth={1.5} />
            Back to the codes
          </Link>
      }
    />
  );
}

/** A code with one saving for what it covers is changed in its own sheet, so the board never turns it into another kind. */
function NotEach({ code }: { code: DiscountCode }) {
  return (
    <>
      <Header title={`Change ${code.code}`} description="The board changes codes that give each product its own saving." />
      <section className="grid max-w-xl gap-4 border border-border bg-surface p-5">
        <p className="text-sm text-foreground">This code gives one saving to everything it covers, so it is changed in its own sheet.</p>
        <Link href={`/discounts?code=${code.id}`} className={buttonVariants({ className: "h-11 w-fit gap-2 sm:h-9" })}>
          Open the code
        </Link>
      </section>
    </>
  );
}

/** The saving a made code's first product has, which a newly tapped product starts with. */
function firstOf(code: DiscountCode | null): Saving {
  const t = code?.targets[0];
  return t?.kind ? { kind: t.kind, value: t.value ?? 0 } : FIRST_SAVING;
}

const whoOf = (c: DiscountCode | null): Who => (c?.batch_size ? "batch" : c?.for_person ? "one" : "anyone");

function Board({ code }: { code: DiscountCode | null }) {
  const { can } = useSession();
  const editable = can("price.change");
  const [draft, setDraft] = useState<Draft>(() => (code ? draftOf(code) : { ...BLANK, applies_to: "each", value: 0 }));
  // Taps and savings not yet made into a code: leaving asks first, so a slip of Back never loses them.
  const [opened] = useState(() => JSON.stringify(draft));
  const [who, setWho] = useState<Who>(() => whoOf(code));
  // The saving set last: a newly tapped product starts with it, and it is offered to every product at once. Kept
  // apart from the products, so it outlives taking that product off, and in a ref too, so tapping stays one callback.
  const [last, setLast] = useState<Saving>(() => firstOf(code));
  const lastRef = useRef(last);
  const [q, setQ] = useState("");
  const [done, setDone] = useState<DiscountCode | null>(null);
  const found = useDiscountPickable(q, true);
  const groups = groupOf(found.data?.items ?? []);
  const save = useSaveDiscountCode();
  const saving = useRef(false);
  const locked = !editable || save.isPending;
  const fields = save.error instanceof ApiError ? (save.error.fields ?? {}) : {};
  const stale = save.error instanceof ApiError && save.error.code === "STALE_VERSION";
  const reset = save.reset;
  const guard = useUnsavedGuard(editable && !done && JSON.stringify(draft) !== opened);

  // Every price any search on this board has fetched, so a product found earlier keeps its new price in the panel.
  const client = useQueryClient();
  const prices: Record<string, number> = {};
  for (const [, data] of client.getQueriesData<{ items: PickSize[] }>({ queryKey: discountKeys.pickables() })) {
    for (const g of groupOf(data?.items ?? [])) prices[g.product_id] = fromPrice(g);
  }

  const toggle = useCallback(
    (g: Group) => {
      reset();
      setDraft((d) => ({ ...d, targets: toggleEach(d.targets, g, lastRef.current) }));
    },
    [reset],
  );
  const setOne = useCallback(
    (productId: string, s: Saving) => {
      reset();
      lastRef.current = s;
      setLast(s);
      setDraft((d) => ({ ...d, targets: setEach(d.targets, productId, s) }));
    },
    [reset],
  );
  const set = (patch: Partial<Draft>) => {
    reset();
    setDraft((d) => ({ ...d, ...patch }));
  };
  const pickWho = (w: Who) => {
    setWho(w);
    // Only a batch sets uses in all (once each); leaving one clears it, and a made code keeps its own limit otherwise.
    set(w === "batch" ? { batch_size: 50, max_uses: 1, for_person: null } : { batch_size: null, for_person: null, ...(who === "batch" ? { max_uses: null } : {}) });
  };

  const submit = () => {
    if (saving.current) return;
    saving.current = true;
    save.mutate(draftBody({ ...draft, applies_to: "each" }, code), {
      onSuccess: (c) => setDone(c),
      onError: (e) => {
        saving.current = false;
        // A refused product is named in the code's list, which sits under the products on a phone.
        if (e instanceof ApiError && Object.keys(e.fields ?? {}).some((f) => f.startsWith("targets"))) {
          document.getElementById("board-summary")?.scrollIntoView({ behavior: "smooth", block: "start" });
        }
      },
    });
  };

  if (done) return <Done code={done} again={code === null} />;

  // A refusal on one product lands on its card; the index is its place on the code.
  const errorOf = (productId: string) => {
    const i = draft.targets.findIndex((t) => t.product_id === productId);
    return i >= 0 ? fields[`targets.${i}`] : undefined;
  };
  const loose = save.error && (stale || !(save.error instanceof ApiError && save.error.fields));

  return (
    <>
      <Header title={code ? `Change ${code.batch_size ? `${code.code}-…` : code.code}` : "Code by product"} />
      {!editable ? <p className="mb-4 text-sm text-muted-foreground">Only owners and admins change prices and codes.</p> : null}
      {loose ? (
        <p role="alert" className="mb-4 text-sm text-danger">
          {stale ? "Someone else changed this code. Go back to the codes and open it again to see their changes." : errorMessage(save.error)}
        </p>
      ) : null}
      <div className="grid gap-6 pb-24 lg:grid-cols-[minmax(0,1fr)_22rem] lg:items-start lg:pb-0">
        <section id="board-products" aria-label="Products" className="grid scroll-mt-4 gap-3">
          <DebouncedSearch value={q} onCommit={setQ} label="Search products by name or SKU" placeholder="Search name or SKU" />
          <div aria-live="polite" aria-busy={found.isFetching || undefined}>
            {found.isPending ? (
              <CardsSkeleton />
            ) : found.error ? (
              <p role="alert" className="text-sm text-danger">{errorMessage(found.error)}</p>
            ) : groups.length === 0 ? (
              <p className="py-6 text-sm text-muted-foreground">{q ? "No product matches." : "No products yet."}</p>
            ) : (
              <ul className="grid grid-cols-2 items-start gap-3 sm:grid-cols-3">
                {groups.map((g) => (
                  <ProductSavingCard key={g.product_id} group={g} on={draft.targets.find((t) => t.product_id === g.product_id)} locked={locked} error={errorOf(g.product_id)} onToggle={toggle} onSet={setOne} />
                ))}
              </ul>
            )}
          </div>
          {found.data && found.data.items.length > 0 && !q ? <p className="text-xs text-muted-foreground">Search to find a product not shown here.</p> : null}
        </section>
        <div id="board-summary" className="scroll-mt-4 lg:sticky lg:top-4">
          <BoardSummary
            draft={draft}
            who={who}
            made={code ? { batch: Boolean(code.batch_size) } : null}
            prices={prices}
            fields={fields}
            locked={locked}
            pending={save.isPending}
            last={last}
            onWho={pickWho}
            onPerson={(p: CodePerson) => set({ for_person: p })}
            onSet={set}
            onSameForAll={() => setDraft((d) => ({ ...d, targets: sameForAll(d.targets, last) }))}
            onSubmit={submit}
            onRemove={(t) => {
              reset();
              setDraft((d) => ({ ...d, targets: d.targets.filter((x) => x.product_id !== t.product_id || x.variant_id !== t.variant_id) }));
            }}
            onFind={(t) => {
              setQ(t.product_name);
              document.getElementById("board-products")?.scrollIntoView({ behavior: "smooth", block: "start" });
            }}
          />
        </div>
      </div>
      <ConfirmDialog open={guard.leaving !== null} onOpenChange={(o) => !o && guard.stay()} title="Leave without saving?" description="The products and savings you chose are not a code yet. If you leave now they are lost." confirmLabel="Leave" onConfirm={guard.leave} destructive />
      {/* On a phone the code sits under the products, so a bar keeps the count and a way to it in reach. */}
      {editable ? (
        <div className="fixed inset-x-0 bottom-0 z-20 flex items-center justify-between gap-3 border-t border-border bg-background/95 px-4 py-3 backdrop-blur-sm lg:hidden">
          <p className="text-sm text-foreground" aria-live="polite">
            {draft.targets.length === 0 ? "Tap a product to start." : `${draft.targets.length} ${draft.targets.length === 1 ? "product" : "products"} on the code`}
          </p>
          <Button type="button" className="h-11 gap-2 px-4" disabled={draft.targets.length === 0} onClick={() => document.getElementById("board-summary")?.scrollIntoView({ behavior: "smooth", block: "start" })}>
            <Check aria-hidden strokeWidth={1.75} />
            Your code
          </Button>
        </div>
      ) : null}
    </>
  );
}

/** After the save: the code, each product's saving, whether a kept code's shopper was emailed, and where to go next. */
function Done({ code, again }: { code: DiscountCode; again: boolean }) {
  return (
    <>
      <Header title={again ? "Code made" : "Code saved"} description="It works in the bag right away, each product with its own saving." />
      <section aria-labelledby="done-code" className="grid max-w-xl gap-4 border border-border bg-surface p-5">
        <h2 id="done-code" className="font-mono text-2xl tracking-wide">{code.batch_size ? `${code.code}-…` : code.code}</h2>
        <SavingsList targets={code.targets} label="Savings on the code" />
        {code.emailed_to || code.email_problem ? <p className={cn("text-sm", code.email_problem ? "text-danger" : "text-foreground")}>{mailWords(code)}</p> : null}
        <div className="flex flex-wrap gap-2">
          <Link href={`/discounts?code=${code.id}`} className={buttonVariants({ className: "h-11 gap-2 sm:h-9" })}>
            Open the code
          </Link>
          <Link href="/discounts" className={buttonVariants({ variant: "outline", className: "h-11 gap-2 sm:h-9" })}>
              <ArrowLeft aria-hidden strokeWidth={1.5} />
              Back to the codes
            </Link>
          {again ? (
            <a href="/discounts/by-product" className={buttonVariants({ variant: "ghost", className: "h-11 gap-2 sm:h-9" })}>
                <LayoutGrid aria-hidden strokeWidth={1.5} />
                Make another
              </a>
          ) : null}
        </div>
      </section>
    </>
  );
}

/** Product cards while they come: a photo, a name and a price each. */
function CardsSkeleton() {
  return (
    <ul aria-label="Loading products" className="grid grid-cols-2 gap-3 sm:grid-cols-3">
      {Array.from({ length: 6 }, (_, i) => (
        <li key={i} className="grid gap-2 border border-border p-2">
          <Skeleton className="aspect-square w-full" />
          <Skeleton className={cn("h-4", skeletonWidth(i))} />
          <Skeleton className={cn("h-3", skeletonWidth(i + 3))} />
        </li>
      ))}
    </ul>
  );
}

/** The whole board while a made code is read: the header, the cards and the code's panel. */
export function BoardSkeleton() {
  return (
    <>
      <Header />
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <div className="grid gap-3">
          <Skeleton className="h-11 w-full sm:h-9" />
          <CardsSkeleton />
        </div>
        <div className="grid gap-4 border border-border p-5">
          <Skeleton className="h-6 w-32" />
          {Array.from({ length: 4 }, (_, i) => (
            <Skeleton key={i} className={cn("h-9", skeletonWidth(i))} />
          ))}
        </div>
      </div>
    </>
  );
}
