import type { Metadata } from "next";

import { ApproveFlow } from "@/features/mcp/components/approve-flow";

export const metadata: Metadata = { title: "Approve a step" };

/** Where an app sends the person to approve a step that needs their fresh code (Phase 18, F3a). */
export default function ApprovePage() {
  return <ApproveFlow />;
}
