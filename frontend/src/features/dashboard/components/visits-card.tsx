"use client";

import { ChartColumn, Clock, Compass, Users } from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";

import { DAY_NAMES, DaypartHeatmap } from "@/components/charts/hour-heatmap";
import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { useSession } from "@/features/auth/components/session-provider";
import { useAudience, useDays, useHeat } from "@/features/visits/api/hooks";
import { DaysChart } from "@/features/visits/components/charts/days-chart";
import { ShareDonut } from "@/features/visits/components/charts/share-donut";
import { busiestPart, DAYPARTS, daypartRows, heatRows } from "@/features/visits/lib/charts";
import { countOf } from "@/features/visits/lib/demand";
import { sourceLabel } from "@/features/visits/lib/visits";
import { cn } from "@/lib/utils";

import { Section } from "./section";

type View = "days" | "hours" | "sources" | "sides";

/** The earlier days' numbers stay while new ones load, so they dim like the Sales card's. */
const DIM = "opacity-80 transition-opacity";

const VIEWS = [
  { value: "days", label: "Days", icon: ChartColumn },
  { value: "hours", label: "Hours", icon: Clock },
  { value: "sources", label: "Sources", icon: Compass },
  { value: "sides", label: "Sides", icon: Users },
] as const;

/**
 * Visits (D4): the range's visits and list joins by day, when in the week people come (the parts of the day, after
 * Corbel's "Visits by time"), where they come from, and which side of the store they open (H7b). Only for people who may look at visits.
 */
export function VisitsCard({ from, to }: { from: string; to: string }) {
  const { can } = useSession();
  const [view, setView] = useState<View>("days");
  if (!can("analytics.view")) return null;
  return (
    <Section
      title="Visits"
      action={<ChoiceToggle label="Visits to show" options={VIEWS} value={view} onChange={setView} className="grid-cols-2 sm:grid-cols-4" itemClassName="min-h-9 px-3 py-1.5" />}
    >
      {view === "days" ? <Days from={from} to={to} /> : view === "hours" ? <Hours from={from} to={to} /> : view === "sources" ? <Sources from={from} to={to} /> : <Days from={from} to={to} sides />}
      <Link href="/visitors" className="justify-self-start text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">
        Open Visitors
      </Link>
    </Section>
  );
}

function Days({ from, to, sides = false }: { from: string; to: string; sides?: boolean }) {
  const days = useDays(from, to);
  if (days.error && !days.data) return <p className="text-sm text-danger">Visits could not load just now.</p>;
  return <DaysChart days={days.data?.days} series={sides ? ["men", "women"] : ["visits", "joins"]} label={sides ? "Visits to the men's and the women's side per day" : "Visits and list joins per day"} className={cn(days.isPlaceholderData && DIM)} />;
}

function Hours({ from, to }: { from: string; to: string }) {
  const heat = useHeat(from, to);
  const parts = useMemo(() => (heat.data ? daypartRows(heatRows(heat.data.cells)) : undefined), [heat.data]);
  const peak = parts ? busiestPart(parts) : null;
  if (heat.error && !heat.data) return <p className="text-sm text-danger">Visits could not load just now.</p>;
  return (
    <div className={cn("grid gap-3", heat.isPlaceholderData && DIM)}>
      <p className="text-sm text-muted-foreground">
        {peak
          ? `Most visits on ${DAY_NAMES[peak.day]} ${DAYPARTS[peak.part].name.toLowerCase()}s, ${keepTimes(DAYPARTS[peak.part].hours)}: ${countOf(peak.visits, "visit", "visits")}.`
          : parts
            ? "No visits in these days."
            : " "}
      </p>
      <DaypartHeatmap rows={parts} parts={DAYPARTS} unit="visits" label="Visits by day of the week and part of the day, in IST" />
    </div>
  );
}

/** "8 AM" never breaks across two lines on a phone. */
const keepTimes = (hours: string) => hours.replace(/ (AM|PM)/g, "\u00a0$1");

function Sources({ from, to }: { from: string; to: string }) {
  const sources = useAudience(from, to, "source");
  const rows = useMemo(() => sources.data?.rows.map((r) => ({ key: r.key, label: r.label || sourceLabel(r.key), value: r.visits })), [sources.data]);
  if (sources.error && !sources.data) return <p className="text-sm text-danger">Visits could not load just now.</p>;
  return <ShareDonut rows={rows} total="Visits" label="Visits by source" empty="No visits in these days." className={cn(sources.isPlaceholderData && DIM)} />;
}
