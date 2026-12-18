"use client";

import { Link2, Plus } from "lucide-react";

import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { Button } from "@/components/ui/button";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useSession } from "@/features/auth/components/session-provider";
import { MarkAllSeen, NewsElsewhere, RowDot } from "@/features/news/components/news-bits";
import { formatStamp } from "@/lib/format";

import { type ShareLink, useShareLinks } from "../api/share-links";
import { ShareLinkSheet, shareState } from "./share-link-sheet";

function sharesText(l: ShareLink): string {
  return l.kind === "lookbook" ? "The lookbook" : l.collection_name;
}

function endsText(l: ShareLink): string {
  return l.ends_at ? formatStamp(l.ends_at) : "No end";
}

function StateCell({ link }: { link: ShareLink }) {
  return <span className={link.live ? "text-sm text-foreground" : "text-sm text-muted-foreground"}>{shareState(link)}</span>;
}

function NameCell({ link }: { link: ShareLink }) {
  return (
    <span className="flex min-w-0 items-center gap-2">
      <span className="truncate text-sm text-foreground">{link.name}</span>
      <RowDot tab="/share-links" row={link.id} />
    </span>
  );
}

const COLUMNS: Column<ShareLink>[] = [
  { id: "name", header: "Name", cell: (l) => <NameCell link={l} /> },
  { id: "shares", header: "Shares", cell: (l) => <span className="text-sm">{sharesText(l)}</span> },
  { id: "gate", header: "Email first", cell: (l) => <span className="text-sm">{l.gate ? "Yes" : "No"}</span> },
  { id: "ends", header: "Ends", cell: (l) => <span className="text-sm tabular-nums">{endsText(l)}</span> },
  { id: "state", header: "Now", cell: (l) => <StateCell link={l} /> },
];

function LinkCard({ link, onOpen }: { link: ShareLink; onOpen: () => void }) {
  return (
    <button type="button" onClick={onOpen} className="grid w-full gap-1 text-left">
      <span className="flex items-baseline justify-between gap-3">
        <NameCell link={link} />
        <StateCell link={link} />
      </span>
      <span className="text-xs text-muted-foreground">
        {sharesText(link)}, {link.gate ? "email first" : "open"}, {endsText(link).toLowerCase()}
      </span>
    </button>
  );
}

/**
 * Share links (Phase 17a): the lookbook or a collection as a private address, with an email gate and an end, switched
 * off at once, never deleted. The open link and a new one live in the address (?link=, ?new=lookbook or
 * ?new=collection&collection=), so the Lookbook and Collection pages open it straight away.
 */
export function ShareLinksView() {
  const { can } = useSession();
  const editable = can("catalog.manage");
  const links = useShareLinks();
  const { params, go } = useListParams();
  const open = params.get("link");
  const making = params.get("new");
  const items = links.data?.items ?? [];
  const opened = open ? items.find((l) => l.id === open) : undefined;
  const close = () => go({ link: "", new: "", collection: "" });
  return (
    <>
      <PageHeader
        title="Share links"
        description="The lookbook or a collection at a private address, for a buyer, a stockist or the press. It stops the moment it is switched off or ends."
        action={
          editable ? (
            <span className="flex flex-wrap items-center gap-2">
              <MarkAllSeen tab="/share-links" />
              <Button type="button" className="h-11 gap-2 sm:h-9" onClick={() => go({ new: "lookbook", link: "" })}>
                <Plus aria-hidden strokeWidth={1.5} />
                New link
              </Button>
            </span>
          ) : null
        }
      />
      {links.data ? <NewsElsewhere tab="/share-links" shown={items.map((l) => l.id)} onOpen={(id) => go({ link: id })} /> : null}
      {!editable ? <p className="mb-4 text-sm text-muted-foreground">Only owners, admins and editors share links.</p> : null}
      {links.isPending ? (
        <div className="border border-border">
          <EntityTableSkeleton columns={COLUMNS.length} />
        </div>
      ) : links.error ? (
        <LoadFailed icon={Link2} title="The links did not load" error={links.error} onRetry={() => void links.refetch()} />
      ) : items.length === 0 ? (
        <div className="border border-border">
          <EmptyState
            icon={Link2}
            title="No links yet"
            text={editable ? "Make the first with New link, or Share on the Lookbook or a collection." : "Links appear here once an owner, admin or editor makes one."}
            action={
              editable ? (
                <Button type="button" className="h-11 gap-2 px-4 sm:h-9" onClick={() => go({ new: "lookbook", link: "" })}>
                  <Plus aria-hidden strokeWidth={1.5} />
                  New link
                </Button>
              ) : undefined
            }
          />
        </div>
      ) : (
        <EntityTable label="Share links" columns={COLUMNS} rows={items} rowKey={(l) => l.id} renderCard={(l) => <LinkCard link={l} onOpen={() => go({ link: l.id })} />} onRowClick={(l) => go({ link: l.id })} />
      )}
      {opened ? <ShareLinkSheet key={opened.id} link={opened} editable={editable} onOpenChange={(o) => !o && close()} /> : null}
      {open && links.data && !opened ? (
        <p role="alert" className="mt-4 text-sm text-danger">
          That link is not here.{" "}
          <Button type="button" variant="link" className="h-11 px-0 sm:h-9" onClick={close}>
            Back to the links
          </Button>
        </p>
      ) : null}
      {making && editable ? (
        <ShareLinkSheet
          key={`new-${making}-${params.get("collection") ?? ""}`}
          link={null}
          start={making === "collection" ? { kind: "collection", collection_id: params.get("collection") ?? "" } : { kind: "lookbook" }}
          editable
          onOpenChange={(o) => !o && close()}
        />
      ) : null}
    </>
  );
}
