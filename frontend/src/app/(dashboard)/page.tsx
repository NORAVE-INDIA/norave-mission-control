import type { Metadata } from "next";

import { KpiTile } from "@/components/shared/kpi-tile";
import { PageHeader } from "@/components/shared/page-header";
import { SystemOverview } from "@/features/system/components/system-overview";

export const metadata: Metadata = { title: "Dashboard" };

export default function DashboardPage() {
  return (
    <>
      <PageHeader title="Dashboard" description="The store and the business at a glance." />
      <div className="grid grid-cols-2 gap-3 sm:gap-4 xl:grid-cols-4">
        <KpiTile label="Sales today" value={null} emptyText="Starts with the first order" />
        <KpiTile label="Orders today" value={null} emptyText="Starts with the first order" />
        <KpiTile label="Average order" value={null} emptyText="Starts with the first order" />
        <KpiTile label="Visitors today" value={null} emptyText="Starts when the store opens" />
      </div>
      <SystemOverview />
    </>
  );
}
