import type { Metadata } from "next";

import { KpiTile } from "@/components/shared/kpi-tile";
import { PageHeader } from "@/components/shared/page-header";
import { ApiLatencyChart } from "@/features/system/components/api-latency-chart";
import { SystemStatusCard } from "@/features/system/components/system-status-card";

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
      <div className="mt-4 grid grid-cols-1 gap-4 lg:grid-cols-3">
        <ApiLatencyChart className="lg:col-span-2" />
        <SystemStatusCard />
      </div>
    </>
  );
}
