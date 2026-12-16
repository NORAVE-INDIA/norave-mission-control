"use client";

import { DepthPlate } from "@/components/brand/depth-plate";
import { useSession } from "@/features/auth/components/session-provider";

/** Morning, afternoon or evening, by the person's own clock. */
function greeting(hour: number): string {
  if (hour < 12) return "Good morning";
  if (hour < 17) return "Good afternoon";
  return "Good evening";
}

/** The home page photographs, shown in turn. */
const PHOTOS = [
  { src: "/brand/home-winter.webp", focus: "50% 38%" },
  { src: "/brand/home-atelier.webp", focus: "50% 50%" },
  { src: "/brand/home-kelpie.webp", focus: "50% 35%" },
  { src: "/brand/home-winter-night.webp", focus: "50% 42%" },
] as const;

/** The dashboard's opening plate: a greeting by first name over the NORAVÉ photographs, shown in turn. */
export function DashboardPlate() {
  const { session } = useSession();
  const now = new Date();
  const first = session.user.full_name.trim().split(/\s+/)[0] || "there";
  const day = now.toLocaleDateString("en-IN", { weekday: "long", day: "numeric", month: "short", year: "numeric" });
  return (
    <DepthPlate
      src={PHOTOS[0].src}
      photos={PHOTOS}
      eyebrow={day}
      title={`${greeting(now.getHours())}, ${first}.`}
      subtitle="The store and the business at a glance."
      heading="h1"
      className="mb-6 h-72 sm:h-80 lg:mb-8 lg:h-[26rem]"
      priority
    />
  );
}
