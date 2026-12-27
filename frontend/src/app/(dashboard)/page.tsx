import type { Metadata } from "next";
import { Unfold } from "@/components/brand/unfold";
import { JourneysLine } from "@/features/campaigns/components/journeys-line";
import { BusinessOverview } from "@/features/dashboard/components/business-overview";
import { DashboardPlate } from "@/features/dashboard/components/dashboard-plate";
import { LandOnCard } from "@/features/dashboard/components/land-on-card";
import { NeedsYou } from "@/features/dashboard/components/needs-you";
import { StockCard } from "@/features/dashboard/components/stock-card";
import { TeamActivity } from "@/features/dashboard/components/team-activity";
import { SystemLine } from "@/features/system/components/system-line";

export const metadata: Metadata = { title: "Dashboard" };

export default function DashboardPage() {
  return (
    <>
      {/* A card opened from search stays in view once the cards above it have loaded (D6). */}
      <LandOnCard />
      <DashboardPlate />
      {/* Now: what waits on this person (D2). Its counts are not repeated below. */}
      <NeedsYou />
      <Unfold order={1}>
        {/* These days: one range for every number under it (D3, D4). */}
        <BusinessOverview />
      </Unfold>
      <Unfold order={2}>
        {/* Right now: supply, the team and the system, whatever days are picked above (D5). */}
        <h2 className="mb-3 font-display text-lg text-foreground">Right now</h2>
        <div className="grid items-start gap-4 lg:grid-cols-2">
          <StockCard />
          <TeamActivity />
        </div>
        <div className="mt-4 grid gap-4">
          <JourneysLine />
          <SystemLine />
        </div>
      </Unfold>
    </>
  );
}
