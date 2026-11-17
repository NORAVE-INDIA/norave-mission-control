import type { Metadata } from "next";
import { Suspense } from "react";

import { AuthCardSkeleton } from "@/features/auth/components/auth-card-skeleton";
import { ResetFlow } from "@/features/auth/components/reset-flow";

// The link carries a secret, so never pass it on to other sites.
export const metadata: Metadata = { title: "Choose a new password", referrer: "no-referrer" };

async function ResetContent({ params }: { params: PageProps<"/reset/[token]">["params"] }) {
  const { token } = await params;
  return <ResetFlow token={token} />;
}

export default function ResetPage({ params }: PageProps<"/reset/[token]">) {
  return (
    <Suspense fallback={<AuthCardSkeleton />}>
      <ResetContent params={params} />
    </Suspense>
  );
}
