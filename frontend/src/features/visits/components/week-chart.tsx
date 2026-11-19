"use client";

import Link from "next/link";
import { useMemo } from "react";
import { ChartColumn } from "lucide-react";

import { Panel } from "@/components/shared/panel";
import { useSession } from "@/features/auth/components/session-provider";

import { useDays } from "../api/hooks";
import { pillRange } from "../lib/demand";
import { rangeError } from "../lib/visits";
import { DaysChart } from "./charts/days-chart";

/** The dashboard's week: visits and list joins for each of the last 7 IST days. Only for people who may look at visits. */
export function WeekChart({ className }: { className?: string }) {
  const { can } = useSession();
  const allowed = can("analytics.view");
  const range = useMemo(() => pillRange(7), []);
  const days = useDays(range.from, range.to, allowed);
  if (!allowed) return null;
  return (
    <Panel
      title="Visits, last 7 days"
      icon={ChartColumn}
      description="Visits and list joins for each day, in IST."
      className={className}
      action={
        <Link href="/demand" className="inline-flex min-h-11 items-center text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-0">
          Open Demand
        </Link>
      }
    >
      {days.error && !days.data ? (
        <p role="alert" className="py-6 text-sm text-danger">{rangeError(days.error)}</p>
      ) : (
        <DaysChart days={days.data?.days} series={["visits", "joins"]} label="Visits and list joins over the last 7 days" />
      )}
    </Panel>
  );
}
