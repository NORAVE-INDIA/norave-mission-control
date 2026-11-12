"use client";

import { DepthPlate } from "@/components/brand/depth-plate";
import { useSession } from "@/features/auth/components/session-provider";

/** Morning, afternoon or evening, by the person's own clock. */
function greeting(hour: number): string {
  if (hour < 12) return "Good morning";
  if (hour < 17) return "Good afternoon";
  return "Good evening";
}

/** The dashboard's opening plate: a greeting by first name over the boots photograph. */
export function DashboardPlate() {
  const { session } = useSession();
  const now = new Date();
  const first = session.user.full_name.trim().split(/\s+/)[0] || "there";
  const day = now.toLocaleDateString("en-IN", { weekday: "long", day: "numeric", month: "short", year: "numeric" });
  return (
    <DepthPlate
      src="/brand/boots.webp"
      plate="No. 01"
      eyebrow={day}
      title={`${greeting(now.getHours())}, ${first}.`}
      subtitle="The store and the business at a glance."
      heading="h1"
      className="mb-6 h-72 sm:h-80 lg:mb-8 lg:h-[26rem]"
      priority
      focus="50% 72%"
    />
  );
}
