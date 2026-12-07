import type { Metadata } from "next";
import { Unfold } from "@/components/brand/unfold";
import { BarcodesTile } from "@/features/barcodes/components/barcodes-tile";
import { BusinessOverview } from "@/features/dashboard/components/business-overview";
import { DashboardPlate } from "@/features/dashboard/components/dashboard-plate";
import { NeedsYou } from "@/features/dashboard/components/needs-you";
import { RunningLowTile } from "@/features/finance/components/running-low-tile";
import { AccountsCard } from "@/features/people/components/accounts-card";
import { TodayCards } from "@/features/visits/components/today-cards";
import { WeekChart } from "@/features/visits/components/week-chart";
import { SystemOverview } from "@/features/system/components/system-overview";

export const metadata: Metadata = { title: "Dashboard" };

export default function DashboardPage() {
  return (
    <>
      <DashboardPlate />
      {/* Now: what waits on this person (D2). Its counts are not repeated below. */}
      <NeedsYou />
      <Unfold>
        {/* These days: one range for every number under it (D3). */}
        <BusinessOverview />
        <h2 className="mb-3 font-display text-lg text-foreground">The store and stock</h2>
        <div className="grid grid-cols-2 gap-3 sm:gap-4 xl:grid-cols-4">
          <TodayCards />
          <AccountsCard />
          <RunningLowTile />
          <BarcodesTile />
        </div>
        <WeekChart className="mt-3 sm:mt-4" />
      </Unfold>
      <Unfold>
        <SystemOverview />
      </Unfold>
    </>
  );
}
