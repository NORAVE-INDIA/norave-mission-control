"use client";

import { Mars, Star, Venus } from "lucide-react";
import { memo } from "react";

import type { Side } from "@/components/shared/side-tabs";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuCheckboxItem, DropdownMenuContent, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useStar, useTrending } from "../api/trending";
import { fitsSide } from "../lib/made-for";

const RAILS = [
  { side: "men", label: "Men's rail", icon: Mars },
  { side: "women", label: "Women's rail", icon: Venus },
] as const;

type Props = {
  id: string;
  name: string;
  /** men, women or everyone: a piece for one side is one tap, a piece for everyone asks which rail. */
  madeFor: string;
  /** Says what happened ("Ranch Felt Hat is on the trending rail.") or why not. */
  onNotice?: (message: string) => void;
  /** icon: a square star for table rows and cards. label: star with words, for the editor header. */
  variant?: "icon" | "label";
  className?: string;
};

/**
 * Stars a product for the trending rail on its side of the store, or takes it off. Live at once, no publish.
 * Only people who may edit the catalog see it.
 */
export const StarButton = memo(function StarButton({ id, name, madeFor, onNotice, variant = "icon", className }: Props) {
  const { can } = useSession();
  const canManage = can("catalog.manage");
  const men = useTrending("men", canManage).data;
  const women = useTrending("women", canManage).data;
  const star = useStar();
  if (!canManage || !men || !women) return null;

  const all = { men, women };
  const rails = RAILS.map((r) => ({ ...r, starred: all[r.side].items.some((i) => i.product_id === id), count: all[r.side].items.length, max: all[r.side].max }))
    // A rail it no longer belongs on is offered while it still hangs there, so it can be taken off.
    .filter((r) => fitsSide(madeFor, r.side) || r.starred)
    .map((r) => ({ ...r, full: !r.starred && r.count >= r.max }));
  const on = rails.filter((r) => r.starred);
  const railName = (side: Side) => (side === "women" ? "women's rail" : rails.length > 1 ? "men's rail" : "trending rail");
  const busy = star.isPending;
  const toggle = ({ side, starred, full, max }: (typeof rails)[number]) => {
    if (busy) return;
    if (full) {
      onNotice?.(`The rail holds ${max}. Unstar one to add another.`);
      return;
    }
    const rail = railName(side);
    star.mutate(
      { id, name, madeFor, side, star: !starred },
      {
        onSuccess: () => onNotice?.(starred ? `${name} is off the ${rail}.` : `${name} is on the ${rail}.`),
        onError: (e) => onNotice?.(`That did not save. ${errorMessage(e)}`),
      },
    );
  };

  const face = (
    <>
      <Star aria-hidden strokeWidth={1.5} className={cn("size-4", on.length > 0 && "fill-current")} />
      {variant === "label" ? <span className="hidden sm:inline">{on.length > 0 ? "Starred" : "Star"}</span> : null}
    </>
  );
  const look =
    variant === "label"
      ? ({ variant: "outline", className: cn("h-11 gap-2 px-3 md:h-9", className) } as const)
      : ({ variant: "ghost", size: "icon", className: cn("size-11 shrink-0 md:size-9", on.length > 0 ? "text-foreground" : "text-muted-foreground", className) } as const);

  if (rails.length === 1) {
    const [only] = rails;
    const rail = railName(only.side);
    const label = only.starred ? `Take ${name} off the ${rail}` : only.full ? `The rail holds ${only.max}. Unstar one to add ${name}.` : `Star ${name} for the ${rail}`;
    return (
      <Button type="button" {...look} aria-pressed={only.starred} aria-label={label} title={label} disabled={busy} onClick={() => toggle(only)}>
        {face}
      </Button>
    );
  }
  const label = `${on.length === 0 ? `Star ${name}` : `${name} is on ${on.length > 1 ? "both rails" : `the ${railName(on[0].side)}`}`}. Choose its rails`;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button type="button" {...look} aria-label={label} title={label} />}>{face}</DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-56">
        {rails.map((r) => {
          const Icon = r.icon;
          return (
            <DropdownMenuCheckboxItem key={r.side} checked={r.starred} disabled={busy || r.full} onCheckedChange={() => toggle(r)}>
              <Icon aria-hidden strokeWidth={1.5} />
              <span className="flex min-w-0 flex-col">
                <span>{r.label}</span>
                <span className="text-xs text-muted-foreground tabular-nums">{r.full ? "Full. Unstar one first." : `${r.count} of ${r.max}`}</span>
              </span>
            </DropdownMenuCheckboxItem>
          );
        })}
      </DropdownMenuContent>
    </DropdownMenu>
  );
});
