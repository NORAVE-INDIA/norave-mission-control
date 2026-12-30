"use client";

import { Copy, ExternalLink, Mars, Venus } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useId, useRef, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { Reveal } from "@/components/shared/reveal";
import type { Side } from "@/components/shared/side-tabs";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { useSite } from "@/features/site/api/hooks";
import { errorMessage } from "@/lib/api/client";
import { duration, ease, easeInOut } from "@/lib/motion";
import { storeBase } from "@/lib/seo";

import { useMakeSideVersion } from "../api/hooks";
import type { Product } from "../api/schemas";
import { useTrending } from "../api/trending";
import { fitsSide, type MadeFor, sideStatus } from "../lib/made-for";
import { MadeForChoice } from "./made-for-choice";

const SIDES = [
  { side: "men", name: "Men's store", shop: "/shop", icon: Mars },
  { side: "women", name: "Women's store", shop: "/women/shop", icon: Venus },
] as const;

type Props = {
  product: Product;
  /** Who it is for on the page right now; it may not be saved yet. */
  madeFor: string;
  /** Left out for someone who may not change it. */
  onMadeFor?: (next: MadeFor) => void;
  /** Something on the page is not saved, so a version made now would miss it. */
  dirty: boolean;
  /** The categories it is in, which its version for the other store joins too; left out until they are known. */
  categories?: string[];
};

/**
 * Who a piece is for and what that means in each store (H9): shown or not, on its trending rail or not, the way to look
 * at it there, and, for a piece that comes in other sizes in the other store, that store's own version in one tap.
 */
export function StoreSides({ product, madeFor, onMadeFor, dirty, categories }: Props) {
  const { can } = useSession();
  const router = useRouter();
  const hintId = useId();
  const canManage = can("catalog.manage");
  const site = useSite();
  // When the site cannot be read, the plain answer: shown where it is made for, and nowhere else.
  const women = site.isPending ? undefined : (site.data?.women.state ?? "everyone");
  const men = useTrending("men", canManage).data;
  const hers = useTrending("women", canManage).data;
  const make = useMakeSideVersion();
  const [asking, setAsking] = useState<Side | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  /** Made, but a category refused it: said here with the way to it, instead of opening it as if all went well. */
  const [short, setShort] = useState<string | null>(null);
  /** isPending arrives a moment after the tap, so a quick second tap would make a second version. */
  const making = useRef(false);
  const live = product.status === "active" && !product.deleted_at;
  const unsaved = madeFor !== product.made_for;
  const base = storeBase();
  const starred = (side: Side) => (side === "women" ? hers : men)?.items.some((i) => i.product_id === product.id) ?? false;

  const confirm = () => {
    if (!asking || !categories || making.current) return;
    making.current = true;
    make.mutate(
      { id: product.id, side: asking, categories },
      {
        onSuccess: ({ product: made, missed }) => {
          // Closed first: Back comes to this page as it was left.
          setAsking(null);
          if (missed === 0) return router.push(`/products/${made.id}`);
          setShort(made.id);
          setProblem(`The version was made, but ${missed === 1 ? "one category" : `${missed} categories`} did not take it. Add it there on its page.`);
        },
        onError: (e) => {
          setAsking(null);
          setProblem(`The version was not made. ${errorMessage(e)}`);
        },
        onSettled: () => {
          making.current = false;
        },
      },
    );
  };

  return (
    <div className="grid gap-3">
      <div>
        <MadeForChoice value={madeFor} onChange={(v) => onMadeFor?.(v)} disabled={!onMadeFor} describedBy={hintId} />
        <div id={hintId}>
          <Reveal show={unsaved}>
            <p role="status" className="pt-2 text-xs text-foreground">
              {live ? "Not saved yet. Save, then publish, and shoppers see the change." : "Not saved yet. Save at the bottom of the page to keep it."}
            </p>
          </Reveal>
          <Reveal show={madeFor === "everyone"}>
            <p className="pt-2 text-xs text-pretty text-muted-foreground">
              Both stores show the same page, with the same photos, price, sizes and stock. Different sizes for women? Choose Men and save, then make a women&apos;s version here.
            </p>
          </Reveal>
        </div>
      </div>
      <ul aria-label="In each store" className="grid border border-border max-sm:divide-y max-sm:divide-border sm:grid-cols-2 sm:divide-x sm:divide-border">
        {SIDES.map(({ side, name, shop, icon: Icon }) => {
          const fits = fitsSide(madeFor, side);
          const status = women ? sideStatus({ madeFor, side, women, live }) : "";
          const rail = starred(side) ? (fits ? "On the trending rail." : "Still starred for this rail. Take the star off at the top.") : "";
          return (
            <li key={side} className="flex min-w-0 items-start gap-3 p-3 sm:p-4">
              <Icon aria-hidden strokeWidth={1.5} className={fits ? "mt-0.5 size-4 shrink-0 text-foreground" : "mt-0.5 size-4 shrink-0 text-muted-foreground"} />
              <div className="grid min-w-0 flex-1 justify-items-start gap-1">
                <h3 className="text-sm font-medium text-foreground">{name}</h3>
                <AnimatePresence mode="wait" initial={false}>
                  <motion.div
                    key={`${status}${rail}`}
                    aria-busy={!status || undefined}
                    className="w-full text-xs text-pretty text-muted-foreground"
                    initial={{ opacity: 0 }}
                    animate={{ opacity: 1, transition: { duration: duration.fast, ease } }}
                    exit={{ opacity: 0, transition: { duration: duration.fast * 0.6, ease: easeInOut } }}
                  >
                    {status ? [status, rail].filter(Boolean).join(" ") : <Skeleton className={side === "men" ? "h-4 w-24" : "h-4 w-32"} />}
                  </motion.div>
                </AnimatePresence>
                {fits && live && !unsaved && base && (side === "men" || women === "everyone") ? (
                  <a href={`${base}${shop}`} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center gap-1.5 text-xs text-muted-foreground underline-offset-4 outline-none hover:text-foreground hover:underline focus-visible:underline sm:min-h-6">
                    See this store
                    <ExternalLink aria-hidden strokeWidth={1.5} className="size-3.5" />
                  </a>
                ) : null}
                {!fits && !unsaved && canManage && !product.deleted_at ? (
                  <Button
                    type="button"
                    variant="outline"
                    className="mt-1 h-11 gap-2 px-3 sm:h-9"
                    disabled={dirty || !categories || make.isPending}
                    onClick={() => {
                      setProblem(null);
                      setShort(null);
                      setAsking(side);
                    }}
                  >
                    <Copy aria-hidden strokeWidth={1.5} />
                    Make a {side}&apos;s version
                  </Button>
                ) : null}
                {!fits && !unsaved && canManage && dirty ? <p className="text-xs text-muted-foreground">Save your changes first.</p> : null}
              </div>
            </li>
          );
        })}
      </ul>
      <Reveal show={!!problem}>
        <p role="alert" className="text-xs text-danger">
          {problem}{" "}
          {short ? (
            <Link href={`/products/${short}`} className="text-foreground underline underline-offset-4">
              Open it
            </Link>
          ) : null}
        </p>
      </Reveal>
      <ConfirmDialog
        open={asking !== null}
        onOpenChange={(o) => !o && !make.isPending && setAsking(null)}
        title={`Make a ${asking ?? "women"}'s version?`}
        description={`For a piece that comes in different sizes for ${asking ?? "women"}. It is a new draft with the same photos, words and categories, and its own page, sizes, price and stock. This one stays as it is.`}
        confirmLabel="Make it"
        pendingLabel="Making it"
        pending={make.isPending}
        onConfirm={confirm}
      />
    </div>
  );
}
