"use client";

import { Ban, BellRing, CalendarDays, CircleCheck, CircleMinus, CircleUserRound, Mail, UserRound } from "lucide-react";
import { useEffect, useMemo, useState } from "react";

import { DebouncedSearch } from "@/components/shared/debounced-search";
import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { IconWords } from "@/components/shared/icon-words";
import { PageHeader } from "@/components/shared/page-header";
import { Pagination } from "@/components/shared/pagination";
import { PxSelect } from "@/components/shared/px-select";
import { StateMark } from "@/components/shared/state-mark";
import { UserAvatar } from "@/components/shared/user-avatar";
import { PlaceMark, SourceMark } from "@/features/visits/components/visit-parts";
import { Button } from "@/components/ui/button";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useMarkSeen } from "@/features/news/api/hooks";
import { MarkAllSeen, NewsElsewhere } from "@/features/news/components/news-bits";
import { formatClock, formatDateIst } from "@/lib/format";
import { cn } from "@/lib/utils";

import { useLists, usePeople } from "../api/hooks";
import type { Person } from "../api/schemas";
import { ACCOUNT_CHOICES, DAY_CHOICES, accountText, listValue, peopleQuery, signupText, whoText } from "../lib/people";
import { PersonSheet } from "./person-sheet";

function Contact({ person }: { person: Person }) {
  // An account has a name: it leads, and the contact goes under it.
  const under = person.name ? whoText(person) : person.phone && person.email ? person.email : "";
  return (
    <span className="flex min-w-48 items-center gap-3">
      <UserAvatar name={person.name || whoText(person)} src={null} className="size-8 shrink-0 text-[0.7rem]" />
      <span className="grid min-w-0">
        <span className="truncate font-medium text-foreground tabular-nums">{person.name || whoText(person)}</span>
        {under ? <span className="truncate text-xs text-muted-foreground">{under}</span> : null}
      </span>
    </span>
  );
}

/** The account at a glance: an envelope, the Google mark, a stop sign when blocked, a bell for notify only. */
function AccountMark({ person, className }: { person: Person; className?: string }) {
  const a = accountText(person.account);
  if (!a) return <IconWords icon={BellRing} className={cn("text-muted-foreground", className)}>Notify me only</IconWords>;
  const icon = person.account?.blocked ? Ban : person.account?.google ? CircleUserRound : Mail;
  return (
    <IconWords icon={icon} className={cn(person.account?.blocked && "font-medium text-danger", className)}>
      {a.label}
    </IconWords>
  );
}

function AccountCell({ person }: { person: Person }) {
  const a = accountText(person.account);
  return (
    <span className="grid">
      <AccountMark person={person} className="text-sm" />
      {a ? <span className="pl-5.5 text-xs whitespace-nowrap text-muted-foreground">Since {a.day}</span> : null}
    </span>
  );
}

function Lists({ person }: { person: Person }) {
  if (person.lists.length === 0) return person.signup_page ? <span className="truncate text-sm">{signupText(person.signup_page)}</span> : <span className="text-sm text-muted-foreground">None</span>;
  const [first, ...rest] = person.lists;
  return (
    <span className="grid min-w-0">
      <span className="truncate text-sm">{first.name}</span>
      {rest.length > 0 ? <span className="text-xs text-muted-foreground">and {rest.length} more</span> : null}
    </span>
  );
}

function Joined({ person }: { person: Person }) {
  const d = new Date(person.joined_at);
  return (
    <span className="grid">
      <span className="text-sm whitespace-nowrap tabular-nums">{formatClock(d)}</span>
      <span className="text-xs whitespace-nowrap text-muted-foreground">{formatDateIst(d)}</span>
    </span>
  );
}

const COLUMNS = 7;

/** The People page: everyone who joined a list or made an account, searched by name, number or email, filtered by
 * account, list and days. */
export function PeopleView() {
  const { params, page, size, go } = useListParams();
  const q = params.get("q") ?? "";
  const listParam = params.get("list") ?? "";
  const days = params.get("days") ?? "";
  const account = params.get("account") ?? "";
  const lists = useLists();
  const seen = useMarkSeen();
  const people = usePeople(peopleQuery({ q, list: listParam, account, days, page, size }));
  // A person can be opened from the address (the link in a visit), then from a click.
  const [clicked, setOpen] = useState<string | null>(null);
  const open = clicked ?? params.get("open");

  const listItems = useMemo(() => [{ value: "", label: "All lists" }, ...(lists.data?.lists ?? []).map((l) => ({ value: listValue(l), label: l.name }))], [lists.data]);
  const columns = useMemo<Column<Person>[]>(
    () => [
      { id: "who", header: "Person", className: "max-w-[16rem]", cell: (p) => <Contact person={p} /> },
      { id: "account", header: "Account", cell: (p) => <AccountCell person={p} /> },
      { id: "agreed", header: "Agreed", cell: (p) => (p.contact_ok ? <StateMark icon={CircleCheck} tone="good">Yes</StateMark> : <StateMark icon={CircleMinus} tone="off">No</StateMark>) },
      { id: "lists", header: "Lists", className: "max-w-[14rem]", cell: (p) => <Lists person={p} /> },
      {
        id: "source",
        header: "First came from",
        cell: (p) => (
          <span className="grid gap-0.5">
            <SourceMark source={p.source} className="text-sm" />
            {p.city ? <PlaceMark place={p.city} className="text-xs text-muted-foreground" /> : null}
          </span>
        ),
      },
      { id: "joined", header: "Joined", cell: (p) => <Joined person={p} /> },
    ],
    [],
  );
  const filtered = Boolean(q || listParam || days || account);
  // Past the last page (the only person on it was removed, or an old bookmark): go to the last page instead of saying nobody is here.
  const total = people.data?.total ?? 0;
  const pastEnd = Boolean(people.data) && !people.isPlaceholderData && people.data?.people.length === 0 && total > 0 && page > 1;
  const lastPage = Math.max(1, Math.ceil(total / size));
  useEffect(() => {
    if (pastEnd) go({ page: lastPage > 1 ? String(lastPage) : "" });
  }, [pastEnd, lastPage, go]);

  return (
    <>
      <PageHeader title="People" action={<MarkAllSeen tab="/people" />} description="Everyone who left their details to hear when something opens, and everyone with an account. Open a person to see their account, lists and visits." />
      {/* A customer who asked to be forgotten is gone from the list, so the news is named here; a tap marks it seen. */}
      <NewsElsewhere tab="/people" shown={[]} title="New" onOpen={(row) => seen.mutate({ kind: "people_forgotten", keys: [row] })} />
      <div className="mb-4 flex flex-wrap items-end gap-3">
        <DebouncedSearch label="Search by name, mobile number or email" placeholder="Name, mobile number or email" value={q} onCommit={(v) => go({ q: v, page: "" })} className="w-full sm:w-72" />
        <div className="grid gap-1.5">
          <span className="tracking-label text-[0.65rem] uppercase text-muted-foreground">Who</span>
          <PxSelect label="Who to show" value={account} items={ACCOUNT_CHOICES} onChange={(v) => go({ account: v, page: "" })} className="h-11 min-w-44 sm:h-9" />
        </div>
        <div className="grid gap-1.5">
          <span className="tracking-label text-[0.65rem] uppercase text-muted-foreground">List</span>
          <PxSelect label="Choose a list" value={listParam} items={listItems} onChange={(v) => go({ list: v, page: "" })} className="h-11 min-w-48 sm:h-9" />
        </div>
        <div className="grid gap-1.5">
          <span className="tracking-label text-[0.65rem] uppercase text-muted-foreground">Days</span>
          <PxSelect label="Days they joined" value={days} items={DAY_CHOICES} onChange={(v) => go({ days: v, page: "" })} className="h-11 min-w-40 sm:h-9" />
        </div>
      </div>
      {people.isPending || pastEnd ? (
        <div className="border border-border">
          <EntityTableSkeleton columns={COLUMNS} wide />
        </div>
      ) : people.error ? (
        <LoadFailed icon={UserRound} title="People did not load" error={people.error} onRetry={() => void people.refetch()} />
      ) : people.data.people.length === 0 ? (
        <div className="border border-border">
          <EmptyState icon={UserRound} title={filtered ? "Nobody matches" : "Nobody is here yet"} text={filtered ? "Try another name, number, list or days." : "People appear here as soon as someone leaves their details on a product that is not open yet, or makes an account."}
            action={
              filtered ? (
                <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => go({ q: "", list: "", days: "", account: "", page: "" })}>
                  Show everyone
                </Button>
              ) : undefined
            }
          />
        </div>
      ) : (
        <div className="border border-border">
          <EntityTable
            wide
            label="People"
            columns={columns}
            rows={people.data.people}
            rowKey={(p) => p.id}
            onRowClick={(p) => setOpen(p.id)}
            renderCard={(p) => (
              <button type="button" onClick={() => setOpen(p.id)} className="grid w-full gap-1 text-left">
                <Contact person={p} />
                <Lists person={p} />
                <span className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                  <AccountMark person={p} />
                  <SourceMark source={p.source} />
                  {p.contact_ok ? <IconWords icon={CircleCheck} className="text-success">Agreed to contact</IconWords> : <IconWords icon={CircleMinus}>Not agreed</IconWords>}
                  <IconWords icon={CalendarDays}>{formatDateIst(new Date(p.joined_at))}</IconWords>
                </span>
              </button>
            )}
          />
          <Pagination page={page} size={size} total={people.data.total} onPageChange={(n) => go({ page: String(n) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
        </div>
      )}
      <PersonSheet id={open} onClose={() => { setOpen(null); if (params.get("open")) go({ open: "" }); }} onOpen={setOpen} />
    </>
  );
}
