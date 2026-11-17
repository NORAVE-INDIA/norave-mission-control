"use client";

import { Aperture } from "lucide-react";
import Link from "next/link";
import { memo, useId, useMemo, useState } from "react";

import { PxSelect } from "@/components/shared/px-select";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";

import { MAX_PINS, useLooks, useProductLooks, useTagProduct, type ProductLook } from "../api/looks";
import { EditorSection } from "./editor-section";

const Thumb = memo(function Thumb({ look }: { look: ProductLook }) {
  return (
    <li>
      <Link href={`/looks/${look.id}`} className="group flex w-24 flex-col gap-1.5 outline-none focus-visible:[&>div]:ring-2 focus-visible:[&>div]:ring-ring">
        <div className="relative h-32 w-24 overflow-hidden bg-surface-strong ring-1 ring-border">
          {look.thumb_url ? (
            // Served from the media bucket, already resized.
            // eslint-disable-next-line @next/next/no-img-element
            <img src={look.thumb_url} alt={look.alt_text} width={320} height={320} loading="lazy" decoding="async" className="size-full object-cover" />
          ) : null}
          {look.visible ? null : <Badge variant="outline" className="absolute bottom-1 left-1 bg-background">Hidden</Badge>}
        </div>
        <span className="truncate text-xs text-foreground group-hover:underline">{look.title || "Untitled look"}</span>
      </Link>
    </li>
  );
});

/**
 * The looks this product is tagged in, and a way to tag it in another. Tagging puts a pin in the middle of the
 * look's photo, and the look opens so the pin can be dragged to the right place. Changes are live at once.
 */
export function ProductLooksSection({ productId, disabled }: { productId: string; disabled: boolean }) {
  const { can } = useSession();
  const canTag = can("content.edit") && !disabled;
  const mine = useProductLooks(productId);
  const all = useLooks();
  const tag = useTagProduct();
  const [choice, setChoice] = useState("");
  const [problem, setProblem] = useState<string | null>(null);
  const selectId = useId();

  const tagged = useMemo(() => new Set((mine.data?.looks ?? []).map((l) => l.id)), [mine.data]);
  const options = useMemo(() => {
    const free = (all.data?.looks ?? []).filter((l) => !tagged.has(l.id) && l.piece_count < MAX_PINS);
    return [{ value: "", label: free.length ? "Choose a look" : "No other look has room" }, ...free.map((l) => ({ value: l.id, label: l.title || "Untitled look" }))];
  }, [all.data, tagged]);

  const submit = () => {
    setProblem(null);
    tag.mutate(
      { lookId: choice, productId },
      { onSuccess: () => setChoice(""), onError: (e) => setProblem(`That did not save. ${errorMessage(e)}`) },
    );
  };

  return (
    <EditorSection id="lookbook" title="Looks with this product" description="The looks this product is tagged in. They show on its page on the store. Changes here are live at once.">
      {mine.isPending ? (
        <div aria-busy aria-label="Loading the looks" className="flex gap-3">
          {Array.from({ length: 3 }, (_, i) => (
            <div key={i} className="flex flex-col gap-1.5">
              <Skeleton className="h-32 w-24" />
              <Skeleton className={i % 2 ? "h-3 w-14" : "h-3 w-20"} />
            </div>
          ))}
        </div>
      ) : mine.isError ? (
        <p className="text-sm text-muted-foreground">The looks did not load. {errorMessage(mine.error)}</p>
      ) : mine.data.looks.length === 0 ? (
        <p className="flex items-center gap-2 py-2 text-sm text-muted-foreground">
          <Aperture aria-hidden strokeWidth={1.5} className="size-4" />
          Not tagged in any look yet.
        </p>
      ) : (
        <ul aria-label="Looks with this product" className="flex flex-wrap gap-3">
          {mine.data.looks.map((l) => (
            <Thumb key={l.id} look={l} />
          ))}
        </ul>
      )}
      {canTag ? (
        <div className="mt-5 flex flex-col gap-2 border-t border-border pt-4 sm:flex-row sm:items-end">
          <div className="flex min-w-0 flex-col gap-1.5 sm:w-72">
            <label htmlFor={selectId} className="text-sm">Tag this product in a look</label>
            <PxSelect id={selectId} value={choice} items={options} onChange={setChoice} disabled={all.isPending || tag.isPending} placeholder="Choose a look" />
          </div>
          <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={!choice || tag.isPending} onClick={submit}>
            {tag.isPending ? "Tagging" : "Tag in this look"}
          </Button>
        </div>
      ) : null}
      <p role="status" aria-live="polite" className={problem ? "mt-3 text-sm text-danger" : "sr-only"}>
        {problem}
      </p>
      <p className="mt-3 text-xs text-muted-foreground">
        To add a new photo or move pins, open the <Link href="/looks" className="underline underline-offset-4">Lookbook</Link>.
      </p>
    </EditorSection>
  );
}
