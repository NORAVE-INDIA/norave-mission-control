"use client";

import { Mars, Users, Venus } from "lucide-react";
import Link from "next/link";

import { Panel } from "@/components/shared/panel";
import { Reveal } from "@/components/shared/reveal";

import { useAudience, useDays } from "../api/hooks";
import { countOf } from "../lib/demand";
import { rangeError, sideHref, type Range } from "../lib/visits";
import { DaysChart } from "./charts/days-chart";
import { StatStrip } from "./stat-strip";

/**
 * The men's side beside the women's (H7b): how many visits opened each, every number opening its own list, then both
 * per day. A visit that opened both counts in each, so the two can come to more than every visit.
 */
export function SidesPanel({ range }: { range: Range }) {
  const split = useAudience(range.from, range.to, "side");
  const days = useDays(range.from, range.to);
  // Each visit is in one group: men only, women only, both or neither.
  const rows = split.data?.by === "side" ? split.data.rows : undefined;
  const only = (key: string) => rows?.find((r) => r.key === key)?.visits ?? 0;
  const both = only("both");
  const neither = only("none");
  const error = split.error ?? days.error;
  return (
    <>
      {split.error && !rows ? null : (
        <StatStrip
          items={[
            { label: "Men's side", icon: Mars, value: rows && only("men") + both, href: sideHref(range, "men") },
            { label: "Women's side", icon: Venus, value: rows && only("women") + both, href: sideHref(range, "women") },
            { label: "Both sides", icon: Users, value: rows && both, href: sideHref(range, "both") },
          ]}
        />
      )}
      <Panel title="Men and Women" icon={Users} description="Visits that opened each side of the store, per day. A visit to both counts in each. The home page is on the men's side.">
        {error && !(rows && days.data) ? (
          <p role="alert" className="py-6 text-sm text-danger">{rangeError(error)}</p>
        ) : (
          <DaysChart days={days.data?.days} series={["men", "women"]} label="Visits to the men's and the women's side per day" />
        )}
        <Reveal show={neither > 0}>
          <Link href={sideHref(range, "none")} className="mt-3 inline-flex min-h-11 items-center text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-0">
            {countOf(neither, "visit", "visits")} opened neither side, or came before the women&apos;s side opened
          </Link>
        </Reveal>
      </Panel>
    </>
  );
}
