"use client";

import { Star } from "lucide-react";
import { memo } from "react";

import { Button } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useStar, useTrending } from "../api/trending";

type Props = {
  id: string;
  name: string;
  /** Says what happened ("Ranch Felt Hat is on the trending rail.") or why not. */
  onNotice?: (message: string) => void;
  /** icon: a square star for table rows and cards. label: star with words, for the editor header. */
  variant?: "icon" | "label";
  className?: string;
};

/**
 * Stars a product for the trending rail on the store's home page, or takes it off. Live at once, no publish.
 * Only people who may edit the catalog see it.
 */
export const StarButton = memo(function StarButton({ id, name, onNotice, variant = "icon", className }: Props) {
  const { can } = useSession();
  const canManage = can("catalog.manage");
  const trending = useTrending(canManage);
  const star = useStar();
  if (!canManage || !trending.data) return null;

  const { items, max } = trending.data;
  const starred = items.some((i) => i.product_id === id);
  const full = !starred && items.length >= max;
  const label = starred ? `Take ${name} off the trending rail` : full ? `The rail holds ${max}. Unstar one to add ${name}.` : `Star ${name} for the trending rail`;

  const busy = star.isPending;
  const toggle = () => {
    if (busy) return;
    if (full) {
      onNotice?.(`The rail holds ${max}. Unstar one to add another.`);
      return;
    }
    star.mutate(
      { id, name, star: !starred },
      {
        onSuccess: () => onNotice?.(starred ? `${name} is off the trending rail.` : `${name} is on the trending rail.`),
        onError: (e) => onNotice?.(`That did not save. ${errorMessage(e)}`),
      },
    );
  };

  const icon = <Star aria-hidden strokeWidth={1.5} className={cn("size-4", starred && "fill-current")} />;
  if (variant === "label") {
    return (
      <Button type="button" variant="outline" aria-pressed={starred} aria-label={label} title={label} className={cn("h-11 gap-2 px-3 md:h-9", className)} disabled={busy} onClick={toggle}>
        {icon}
        <span className="hidden sm:inline">{starred ? "Starred" : "Star"}</span>
      </Button>
    );
  }
  return (
    <Button type="button" variant="ghost" size="icon" aria-pressed={starred} aria-label={label} title={label} className={cn("size-11 shrink-0 md:size-9", starred ? "text-foreground" : "text-muted-foreground", className)} disabled={busy} onClick={toggle}>
      {icon}
    </Button>
  );
});
