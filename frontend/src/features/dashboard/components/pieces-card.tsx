"use client";

import { Heart, ShoppingBag } from "lucide-react";
import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";

import { BarList, BarListSkeleton } from "@/components/charts/bar-list";
import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { useSession } from "@/features/auth/components/session-provider";
import { useDemand } from "@/features/visits/api/hooks";
import { countText, rankProducts } from "@/features/visits/lib/demand";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { Section } from "./section";

type Sold = { id: string; name: string; sales_paise: number }[];
type View = "sold" | "wanted";

const VIEWS = [
  { value: "sold", label: "Sold", icon: ShoppingBag },
  { value: "wanted", label: "Wanted", icon: Heart },
] as const;

/** The most bars Wanted draws, as Sold's list is the range's few products. */
const WANTED_LIMIT = 8;

/**
 * Products (D4): Sold, invoiced sales by product for money roles, and Wanted, the products shoppers put in a bag or
 * joined the list of, for everyone who may look at visits. Each bar opens what it counts. `sold` is undefined while the
 * overview loads, so the card waits instead of showing Wanted first, and null when the person sees no money.
 */
export function PiecesCard({ sold, from, to }: { sold: Sold | null | undefined; from: string; to: string }) {
  const { can } = useSession();
  const router = useRouter();
  const wantedAllowed = can("analytics.view");
  const [picked, setPicked] = useState<View>("sold");
  const view: View = sold && sold.length > 0 ? (wantedAllowed ? picked : "sold") : "wanted";
  if (sold === undefined) {
    return (
      <Section title="Products">
        <BarListSkeleton className="md:grid-cols-1" />
      </Section>
    );
  }
  if (view === "wanted" && !wantedAllowed) return null;
  return (
    <Section
      title="Products"
      action={
        sold && sold.length > 0 && wantedAllowed ? (
          <ChoiceToggle label="Products to show" options={VIEWS} value={view} onChange={setPicked} itemClassName="min-h-9 px-3 py-1.5" />
        ) : null
      }
    >
      {view === "sold" && sold ? (
        <BarList
          label="Invoiced sales by product"
          className="md:grid-cols-1"
          items={sold.map((p) => ({ key: p.id, label: p.name, value: p.sales_paise, valueText: formatPaise(p.sales_paise) }))}
          onSelect={(id) => router.push(`/margin?range=365&by=sizes&product=${id}`)}
        />
      ) : (
        <Wanted from={from} to={to} open={(id) => router.push(can("catalog.view") ? `/products/${id}` : "/demand")} />
      )}
    </Section>
  );
}

function Wanted({ from, to, open }: { from: string; to: string; open: (id: string) => void }) {
  const demand = useDemand(from, to);
  const rows = useMemo(
    () => (demand.data ? rankProducts(demand.data.products, "wanted").filter((p) => p.wanted > 0).slice(0, WANTED_LIMIT) : undefined),
    [demand.data],
  );
  if (!rows) {
    return demand.error ? <p className="text-sm text-danger">Wanted could not load just now.</p> : <BarListSkeleton className="md:grid-cols-1" />;
  }
  const dim = demand.isPlaceholderData && "opacity-80 transition-opacity";
  if (rows.length === 0) return <p className="text-sm text-muted-foreground">Nobody put a piece in the bag or joined its list in these days.</p>;
  return (
    <BarList
      label="Products put in a bag or on a list"
      className={cn("md:grid-cols-1", dim)}
      items={rows.map((p) => ({ key: p.id, label: p.name, value: p.wanted, valueText: `${countText(p.wanted)} wanted it` }))}
      onSelect={open}
    />
  );
}
