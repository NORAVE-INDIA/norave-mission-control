import type { Metadata } from "next";

import { Unfold } from "@/components/brand/unfold";
import { KpiTile } from "@/components/shared/kpi-tile";
import { DashboardPlate } from "@/features/dashboard/components/dashboard-plate";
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
          <TodayCards />
          <KpiTile label="Sales today" value={null} emptyText="Starts with the first order" />
          <KpiTile label="Orders today" value={null} emptyText="Starts with the first order" />
          <KpiTile label="Average order" value={null} emptyText="Starts with the first order" />
          <AccountsCard />
        </div>
        <WeekChart className="mt-3 sm:mt-4" />
      </Unfold>
      <Unfold>
        <SystemOverview />
      </Unfold>
    </>
  );
}
