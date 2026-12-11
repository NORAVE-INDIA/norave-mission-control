"use client";

import { BookOpen, Download, IdCard, QrCode, ScanBarcode } from "lucide-react";

import { PageHeader } from "@/components/shared/page-header";
import { useSession } from "@/features/auth/components/session-provider";
import { openSearch } from "@/features/search/lib/open-search";

import { GoogleMapsTool } from "./google-maps-tool";
import { ToolCard } from "./tool-card";

// The workspace portal on the owner's Mac (npm run workspace). Its two tools cannot run on a server: the Instagram
// downloader is a scraper Instagram's terms forbid there, and the docs viewer reads the workspace files themselves.
const PORTAL = "http://localhost:5180";

/**
 * The team tool directory. Makers load only on their own pages; the scanner uses the same entry as the top bar.
 * The workspace portal remains available only to the owner in local development.
 */
export function ToolsView() {
  const { session, can } = useSession();
  const onMac = process.env.NODE_ENV === "development" && session.user.role === "owner";
  return (
    <>
      <PageHeader title="Tools" description="Make something to share, prepare a print or find a piece. Choose a tool to get started." />
      <div className="grid gap-10">
        <div className={`grid gap-4 sm:grid-cols-2 ${can("leads.manage") ? "" : "xl:grid-cols-3"}`}>
          <ToolCard id="qr-code" title="QR code" description="Turn a store page into a code for tags, packaging and prints." icon={QrCode} href="/tools/qr-code" />
          <ToolCard id="visiting-card" title="Visiting card" description="Make your card with the house brand, ready to print or share." icon={IdCard} href="/tools/visiting-card" />
          <ToolCard id="barcode-scanner" title="Barcode scanner" description="Scan a label to find its piece and size in the catalog." icon={ScanBarcode} actionLabel="Open scanner" onClick={() => openSearch({ scan: true })} />
          {can("leads.manage") ? <GoogleMapsTool /> : null}
        </div>
        {onMac ? (
          <section aria-labelledby="mac-tools" className="grid gap-3">
            <h2 id="mac-tools" className="text-xs tracking-label text-muted-foreground uppercase">
              On this Mac
            </h2>
            <p className="text-sm text-muted-foreground">Open the workspace on this computer to use these tools.</p>
            <div className="grid gap-3 sm:grid-cols-2">
              <ToolCard id="instagram-downloader" title="Instagram downloader" description="Save a post's photos and videos from Instagram." href={`${PORTAL}/#/tools/instagram`} icon={Download} compact external />
              <ToolCard id="workspace-documents" title="Workspace documents" description="Read and search the brand, product and planning documents." href={`${PORTAL}/`} icon={BookOpen} compact external />
            </div>
          </section>
        ) : null}
      </div>
    </>
  );
}
