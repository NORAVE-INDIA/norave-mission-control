"use client";

import { IndianRupee, Package, ShoppingBasket, UserCheck, UserRound } from "lucide-react";
import Link from "next/link";
import { useEffect } from "react";

import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import {
  type Column,
  EntityTable,
  EntityTableSkeleton,
} from "@/components/shared/entity-table";
import { IconWords } from "@/components/shared/icon-words";
import { PageHeader } from "@/components/shared/page-header";
import { Pagination } from "@/components/shared/pagination";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useSession } from "@/features/auth/components/session-provider";
import { formatStamp } from "@/lib/format";
import { formatPaise } from "@/lib/money";

import { useBagsLeft } from "../api/hooks";
import type { LeftBag } from "../api/schemas";
import { StatStrip } from "./stat-strip";
import { DeviceMark, PlaceMark, SourceMark } from "./visit-parts";

/** A bag's pieces in words: "2 × Ranch Hat (M), Classic Belt (32)". */
export function piecesText(b: LeftBag): string {
  return b.lines
    .map((l) => {
      const detail = [l.size, l.colour].filter(Boolean).join(", ");
      return `${l.quantity > 1 ? `${l.quantity} × ` : ""}${l.name}${detail ? ` (${detail})` : ""}`;
    })
    .join(", ");
}

/** Where a bag came from (E10c): the source with its icon, then the place and device with theirs. */
function CameFrom({ bag }: { bag: LeftBag }) {
  const source = bag.source ? bag.source.charAt(0).toUpperCase() + bag.source.slice(1) : "";
  return (
    <span className="grid gap-0.5 text-sm">
      <SourceMark source={source} />
      {bag.city || bag.device ? (
        <span className="flex flex-wrap items-center gap-x-3 text-xs text-muted-foreground">
          {bag.city ? <PlaceMark place={bag.city} /> : null}
          {bag.device ? <DeviceMark device={bag.device} /> : null}
        </span>
      ) : null}
    </span>
  );
}

/** Whose bag: a guest's, or an account's (with the person for roles that may see People). */
export function Owner({ bag }: { bag: LeftBag }) {
  if (!bag.signed_in) return <IconWords icon={UserRound} className="text-sm text-muted-foreground">Guest</IconWords>;
  return (
    <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
      <IconWords icon={UserCheck} className="text-sm text-foreground">Signed in</IconWords>
      {bag.person_id ? (
        <Link href={`/people?open=${encodeURIComponent(bag.person_id)}`} className="text-sm text-foreground underline underline-offset-4">
          See the person
        </Link>
      ) : null}
    </span>
  );
}

const COLUMNS: Column<LeftBag>[] = [
  {
    id: "who",
    header: "Whose",
    cell: (b) => <Owner bag={b} />,
  },
  {
    id: "when",
    header: "Last changed",
    cell: (b) => (
      <span className="text-sm text-foreground">
        {formatStamp(b.updated_at)}
      </span>
    ),
  },
  {
    id: "pieces",
    header: "In the bag",
    cell: (b) => (
      <span className="text-sm text-foreground">{piecesText(b)}</span>
    ),
  },
  {
    id: "value",
    header: "Value today",
    cell: (b) => (
      <span className="text-sm tabular-nums text-foreground">
        {formatPaise(b.value_paise)}
      </span>
    ),
  },
  {
    id: "from",
    header: "Came from",
    cell: (b) => <CameFrom bag={b} />,
  },
];

/**
 * Bags left behind: bags with something in them that nobody has changed for a day. A guest's bag belongs to a browser
 * and has nobody behind it; a signed in shopper's bag shows Signed in, and roles that may see People can open the
 * person. Nobody is written to from here (bag reminders need their own yes, S16c).
 */
export function BagsLeftView() {
  const { page, size, go } = useListParams();
  const { data, isPending, error, refetch } = useBagsLeft(page, size);
  // Past the last page (bags expired since, or an old link): go to the last page instead of showing nothing.
  const lastPage = Math.max(1, Math.ceil((data?.count ?? 0) / size));
  useEffect(() => {
    if (data && data.bags.length === 0 && data.count > 0 && page > lastPage) go({ page: lastPage > 1 ? String(lastPage) : "" });
  }, [data, page, lastPage, go]);
  const { can } = useSession();
  // Said once under the list, never as a dead button: why the person does not open for this role.
  const hiddenPeople = !can("people.view") && (data?.bags.some((b) => b.signed_in) ?? false);
  return (
    <>
      <PageHeader
        title="Bags left behind"
        description="Bags with something in them that nobody has changed for a day. Kept for 30 days."
      />
      <div className="flex flex-col gap-8">
        {/* A list that did not load says so once, never number cards left loading. */}
        {error && !data ? null : (
          <StatStrip
            items={[
              { label: "Bags", icon: ShoppingBasket, value: data?.count },
              { label: "Pieces", icon: Package, value: data?.pieces },
              {
                label: "Value today",
                icon: IndianRupee,
                value: data?.value_paise,
                format: formatPaise,
              },
            ]}
          />
        )}
        {error && !data ? (
          <LoadFailed icon={ShoppingBasket} title="The bags did not load" error={error} onRetry={() => void refetch()} />
        ) : isPending ? (
          <EntityTableSkeleton columns={COLUMNS.length} />
        ) : data.count === 0 ? (
          <EmptyState
            icon={ShoppingBasket}
            title="No bags left behind"
            text="When a shopper leaves pieces in their bag for a day, the bag shows here."
          />
        ) : (
          <div className="flex flex-col gap-3">
            <EntityTable
              label="Bags left behind"
              columns={COLUMNS}
              rows={data.bags}
              rowKey={(b) => b.id}
              renderCard={(b) => (
                <div className="grid gap-1.5">
                  <span className="text-sm text-foreground">
                    {piecesText(b)}
                  </span>
                  <span className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground">
                    <span className="tabular-nums">
                      {formatPaise(b.value_paise)}
                    </span>
                    <span>{formatStamp(b.updated_at)}</span>
                  </span>
                  <CameFrom bag={b} />
                  <Owner bag={b} />
                </div>
              )}
            />
            {hiddenPeople ? (
              <p className="text-sm text-muted-foreground">
                Signed in means the bag belongs to a shopper&apos;s account. Only owners, admins and operations open the person.
              </p>
            ) : null}
            <Pagination page={page} size={size} total={data.count} onPageChange={(n) => go({ page: String(n) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
          </div>
        )}
      </div>
    </>
  );
}
