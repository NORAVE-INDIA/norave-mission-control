"use client";

import { ArrowUpRight, BookOpen, Download, type LucideIcon } from "lucide-react";

import { PageHeader } from "@/components/shared/page-header";
import { TitleIcon } from "@/components/shared/title-icon";
import { useSession } from "@/features/auth/components/session-provider";

import { CardMaker } from "./card-maker";
import { QrMaker } from "./qr-maker";

// The workspace portal on the owner's Mac (npm run workspace). Its two tools cannot run on a server: the Instagram
// downloader is a scraper Instagram's terms forbid there, and the docs viewer reads the workspace files themselves.
const PORTAL = "http://localhost:5180";
const MAC_TOOLS: { title: string; text: string; href: string; icon: LucideIcon }[] = [
  { title: "Instagram downloader", text: "Saves a post's photos and videos from Instagram.", href: `${PORTAL}/#/tools/instagram`, icon: Download },
  { title: "Workspace documents", text: "The brand, legal, product and plan documents, to read and search.", href: `${PORTAL}/`, icon: BookOpen },
];

function MacTool({ tool }: { tool: (typeof MAC_TOOLS)[number] }) {
  return (
    <a
      href={tool.href}
      target="_blank"
      rel="noopener noreferrer"
      className="group flex min-h-11 items-start justify-between gap-4 border border-border p-4 transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring sm:p-5"
    >
      <span className="grid gap-1">
        <span className="flex items-center gap-2 text-sm font-medium text-foreground">
          <TitleIcon icon={tool.icon} />
          {tool.title}
        </span>
        <span className="text-xs text-muted-foreground">{tool.text}</span>
      </span>
      <ArrowUpRight aria-hidden strokeWidth={1.5} className="size-4 shrink-0 text-muted-foreground transition-colors group-hover:text-foreground" />
    </a>
  );
}

/**
 * Tools (Phase 17d): small makers every role may use, that keep nothing: the QR code and the visiting card. On the
 * owner's Mac (next dev) the owner also finds the workspace portal's two tools that stay on that Mac.
 */
export function ToolsView() {
  const { session } = useSession();
  const onMac = process.env.NODE_ENV === "development" && session.user.role === "owner";
  return (
    <>
      <PageHeader title="Tools" description="Small makers for the team. Nothing made here is kept, so make it again whenever you need it." />
      <div className="grid gap-6">
        <QrMaker />
        <CardMaker />
        {onMac ? (
          <section aria-labelledby="mac-tools" className="grid gap-3">
            <h2 id="mac-tools" className="text-xs tracking-label text-muted-foreground uppercase">
              On this Mac
            </h2>
            <div className="grid gap-3 sm:grid-cols-2">
              {MAC_TOOLS.map((t) => (
                <MacTool key={t.title} tool={t} />
              ))}
            </div>
          </section>
        ) : null}
      </div>
    </>
  );
}
