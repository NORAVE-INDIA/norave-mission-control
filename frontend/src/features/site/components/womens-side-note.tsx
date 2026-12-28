"use client";

import { ExternalLink, EyeOff, Users } from "lucide-react";
import Link from "next/link";

import { Reveal } from "@/components/shared/reveal";
import { storeBase } from "@/lib/seo";

import { useSite } from "../api/hooks";

/**
 * Above a list on the women's side: that shoppers do not see it while her side is off or open to the team only, with
 * the way to open it, or the way to look at it on the store once everyone can.
 */
export function WomensSideNote({ path }: { path: string }) {
  const state = useSite().data?.women.state;
  const base = storeBase();
  const Icon = state === "team" ? Users : EyeOff;
  return (
    <Reveal show={state !== undefined && (state !== "everyone" || base !== null)}>
      {state === "everyone" ? (
        <a href={`${base}${path}`} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center gap-1.5 text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-0">
          See it on the store
          <ExternalLink aria-hidden className="size-3.5" strokeWidth={1.5} />
        </a>
      ) : (
        <p className="flex items-start gap-2.5 border border-border bg-surface px-4 py-3 text-sm text-foreground">
          <Icon aria-hidden strokeWidth={1.5} className="mt-0.5 size-4 shrink-0" />
          <span>
            {state === "team" ? "The women's side is open to the team only, so shoppers do not see this yet. " : "The women's side is off, so shoppers do not see this yet. "}
            <Link href="/site?part=women" className="underline underline-offset-4">
              Choose who sees it
            </Link>
          </span>
        </p>
      )}
    </Reveal>
  );
}
