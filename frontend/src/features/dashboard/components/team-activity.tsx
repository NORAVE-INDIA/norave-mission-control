"use client";

import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import Link from "next/link";
import { memo, useMemo } from "react";

import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useAuditLog } from "@/features/audit/api/hooks";
import type { AuditItem } from "@/features/audit/api/schemas";
import { DEFAULT_FILTERS } from "@/features/audit/lib/filters";
import { describeAudit } from "@/features/audit/lib/sentence";
import { useSession } from "@/features/auth/components/session-provider";
import { formatDateTime } from "@/lib/format";
import { duration, ease } from "@/lib/motion";
import { cn } from "@/lib/utils";

import { Section } from "./section";

/** The most changes the card lists. */
const SHOWN = 8;
// shortcut: reads the newest 100 entries and keeps the team's doings, so over 92 sign-ins and tool reads in a row show
// fewer than 8; add a "changes only" filter to the audit route if that ever happens.
const LATEST = { ...DEFAULT_FILTERS, size: 100 } as const;
/**
 * Entries that are not the team doing something: signing in and out, an app reading through a tool, and the yes to an
 * app's step (the step itself is logged as its own change). Downloads stay: an owner wants to see who took what.
 */
const NOT_CHANGES = new Set(["session", "mcp_tool", "mcp_approval"]);

/** The page each kind of record is changed on; one record opens itself where its page can. Anything else opens the log. */
const RECORD: Record<string, (id: string) => string> = {
  product: (id) => `/products/${id}`,
  collection: (id) => `/collections/${id}`,
  batch: (id) => `/batches/${id}`,
  look: (id) => `/looks/${id}`,
  invoice: (id) => `/invoices/${id}`,
  order: (id) => `/orders?open=${id}`,
  ticket: (id) => `/complaints?open=${id}`,
  purchase_order: (id) => `/purchase-orders?po=${id}`,
  expense: (id) => `/expenses?expense=${id}`,
};
const PAGE: Record<string, string> = {
  media_asset: "/media",
  site: "/site",
  page_section: "/pages",
  trending: "/trending",
  size_chart: "/size-charts",
  discount_code: "/discounts",
  lead: "/leads",
  vendor: "/vendors",
  share_link: "/share-links",
  board_card: "/board",
  partners: "/partners",
  recurring_cost: "/expenses",
  settlement: "/payouts",
  integration: "/integrations",
  seller: "/invoices/seller",
  seller_profile: "/invoices/seller",
  staff: "/team",
  staff_user: "/team",
  people: "/people",
  mcp_connection: "/account",
};

/** Where one change opens: its record, else the page it was made on, else the log. Exported for the tests. */
export function changeHref(item: Pick<AuditItem, "entity" | "entity_id">): string {
  const id = item.entity_id ? encodeURIComponent(item.entity_id) : "";
  const record = RECORD[item.entity];
  if (record && id) return record(id);
  return PAGE[item.entity] ?? "/audit";
}

/**
 * Team activity (D5): the last changes by the team, newest first, naming the app when one came through a connected
 * app ("through Claude Code"). Owners and admins only, like the Audit log, so every line may open its page.
 */
export function TeamActivity() {
  const { can } = useSession();
  const allowed = can("audit.view");
  // A team change sends no live note (only orders, stock and batches do), so the list asks again each minute while in view.
  const log = useAuditLog(LATEST, allowed, 60_000);
  const changes = useMemo(() => log.data?.items.filter((i) => !NOT_CHANGES.has(i.entity)).slice(0, SHOWN), [log.data]);
  if (!allowed) return null;
  return (
    <Section
      title="Team activity"
      className="lg:only:col-span-2"
      action={
        <Link href="/audit" className="text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">
          Open Audit log
        </Link>
      }
    >
      {changes ? (
        changes.length === 0 ? (
          <p className="text-sm text-muted-foreground">Nothing done by the team yet.</p>
        ) : (
          // New changes slide in at the top as they arrive (D6); never more than 8 rows, and not on the first show.
          <ul className="grid divide-y divide-border">
            <AnimatePresence initial={false}>
              {changes.map((i) => (
                <ChangeRow key={i.id} item={i} />
              ))}
            </AnimatePresence>
          </ul>
        )
      ) : log.error ? (
        <p className="text-sm text-danger">The team&apos;s changes could not load just now.</p>
      ) : (
        <ChangesSkeleton />
      )}
    </Section>
  );
}

const ChangeRow = memo(function ChangeRow({ item }: { item: AuditItem }) {
  const when = new Date(item.created_at);
  const still = useReducedMotion();
  return (
    // The rows below slide down to make room, and the oldest fades out as it leaves the eight.
    <motion.li
      layout={still ? false : "position"}
      initial={still ? { opacity: 0 } : { opacity: 0, y: -8 }}
      animate={{ opacity: 1, y: 0 }}
      exit={{ opacity: 0 }}
      transition={{ duration: still ? 0 : duration.base, ease }}
    >
      <Link
        href={changeHref(item)}
        className="-mx-1 grid gap-0.5 px-1 py-2.5 transition-colors hover:bg-muted/40 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        <span className="text-sm text-foreground">{describeAudit(item)}</span>
        <span className="text-xs text-muted-foreground">
          {item.actor_label}
          {item.via ? `, through ${item.via}` : ""},{" "}
          <time dateTime={item.created_at} className="tabular-nums">
            {Number.isNaN(when.getTime()) ? "unknown time" : formatDateTime(when)}
          </time>
        </span>
      </Link>
    </motion.li>
  );
});

function ChangesSkeleton() {
  return (
    <div role="status" aria-label="Loading the team's changes" className="grid divide-y divide-border">
      {Array.from({ length: 5 }, (_, i) => (
        <div key={i} className="grid gap-1.5 py-2.5">
          <Skeleton className={cn("h-4", skeletonWidth(i))} />
          <Skeleton className="h-3 w-28" />
        </div>
      ))}
    </div>
  );
}
