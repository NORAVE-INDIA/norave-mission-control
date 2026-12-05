import type { Metadata } from "next";
import { Suspense } from "react";

import { PermissionGate } from "@/components/shared/permission-gate";
import { BotDetail, BotDetailSkeleton } from "@/features/ai/components/bot-detail";

export const metadata: Metadata = { title: "AI bot" };

async function Detail({ params }: { params: PageProps<"/ai-bots/[key]">["params"] }) {
  const { key } = await params;
  return <BotDetail botKey={key} />;
}

export default function AIBotPage({ params }: PageProps<"/ai-bots/[key]">) {
  return (
    <PermissionGate permission="catalog.view">
      <Suspense fallback={<BotDetailSkeleton />}>
        <Detail params={params} />
      </Suspense>
    </PermissionGate>
  );
}
