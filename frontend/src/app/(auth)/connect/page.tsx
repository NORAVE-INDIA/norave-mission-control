import type { Metadata } from "next";
import { Suspense } from "react";

import { AuthCardSkeleton } from "@/features/auth/components/auth-card-skeleton";
import { ConnectFlow } from "@/features/mcp/components/connect-flow";

export const metadata: Metadata = { title: "Connect an app" };

/** Where an app such as Claude Code asks to connect (Phase 18, the OAuth authorization address). */
export default function ConnectPage() {
  return (
    <Suspense fallback={<AuthCardSkeleton />}>
      <ConnectFlow />
    </Suspense>
  );
}
