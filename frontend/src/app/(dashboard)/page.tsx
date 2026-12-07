import type { Metadata } from "next";
import { Unfold } from "@/components/brand/unfold";
import { BarcodesTile } from "@/features/barcodes/components/barcodes-tile";
import { ComplaintsTile } from "@/features/complaints/components/complaints-tile";
import { BusinessOverview } from "@/features/dashboard/components/business-overview";
import { DashboardPlate } from "@/features/dashboard/components/dashboard-plate";
import { NeedsYou } from "@/features/dashboard/components/needs-you";
import { OrderTiles } from "@/features/orders/components/order-tiles";
import { AccountsCard } from "@/features/people/components/accounts-card";
import { TodayCards } from "@/features/visits/components/today-cards";
import { WeekChart } from "@/features/visits/components/week-chart";
import { SystemOverview } from "@/features/system/components/system-overview";

export const metadata: Metadata = { title: "Dashboard" };

export default function DashboardPage() {
  return (
    <>
      <DashboardPlate />
      {/* What waits on this person now (D2), before the business for a range of days. */}
      <NeedsYou />
      <Unfold>
        {/* The business for a range of days (13d), then the team's day-to-day tiles. */}
        <BusinessOverview />
        <h2 className="mb-3 font-display text-lg text-foreground">Today</h2>
        <div className="grid grid-cols-2 gap-3 sm:gap-4 xl:grid-cols-4">
          <OrderTiles />
          <ComplaintsTile />
          <AccountsCard />
          <TodayCards />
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
