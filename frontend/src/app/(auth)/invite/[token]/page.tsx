import type { Metadata } from "next";
import { Suspense } from "react";

import { AuthCardSkeleton } from "@/features/auth/components/auth-card-skeleton";
import { InviteFlow } from "@/features/auth/components/invite-flow";

// The link carries a secret, so never pass it on to other sites.
export const metadata: Metadata = { title: "Accept your invite", referrer: "no-referrer" };

async function InviteContent({ params }: { params: PageProps<"/invite/[token]">["params"] }) {
  const { token } = await params;
  return <InviteFlow token={token} />;
}

export default function InvitePage({ params }: PageProps<"/invite/[token]">) {
  return (
    <Suspense fallback={<AuthCardSkeleton />}>
      <InviteContent params={params} />
    </Suspense>
  );
}
