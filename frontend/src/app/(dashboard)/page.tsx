import type { Metadata } from "next";
import { Unfold } from "@/components/brand/unfold";
import { BarcodesTile } from "@/features/barcodes/components/barcodes-tile";
import { ComplaintsTile } from "@/features/complaints/components/complaints-tile";
import { DashboardPlate } from "@/features/dashboard/components/dashboard-plate";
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
      <Unfold>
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
