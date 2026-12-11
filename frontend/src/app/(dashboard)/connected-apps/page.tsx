import type { Metadata } from "next";

import { PageHeader } from "@/components/shared/page-header";
import { ConnectedApps } from "@/features/mcp/components/connected-apps";

export const metadata: Metadata = { title: "Connected apps" };

/** Connected apps (Phase 18): the address apps such as Claude Code connect to, and the apps that act for each member. */
export default function ConnectedAppsPage() {
  return (
    <>
      <PageHeader title="Connected apps" description="Connect Claude Code, Claude or ChatGPT to Mission Control. They act for you with exactly your role, and ask before any change." />
      <ConnectedApps />
    </>
  );
}
