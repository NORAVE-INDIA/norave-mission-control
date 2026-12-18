"use client";

import { Equal, Handshake, SlidersHorizontal, X } from "lucide-react";
import { useRef, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { PxSelect } from "@/components/shared/px-select";
import { UserAvatar } from "@/components/shared/user-avatar";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatDateIst } from "@/lib/format";

import { equalShares, type Partner, type PartnerSet, shareWords, usePartners, useSavePartners } from "../api/partners";

const MODES = [
  { value: "equal", label: "Equal shares", icon: Equal },
  { value: "set", label: "Set shares", icon: SlidersHorizontal },
] as const;

const ROLE: Record<string, string> = { owner: "Owner", admin: "Admin", editor: "Editor", operations: "Operations", finance: "Finance", viewer: "Viewer" };

type Row = { staff_id: string; name: string; role: string; share: string };

/** A typed percent ("33.5", up to two decimals) in basis points, or NaN when it is not one (blank, "50abc"). */
function toBP(share: string): number {
  const t = share.trim().replace(",", ".");
  return /^\d{1,3}(\.\d{1,2})?$/.test(t) ? Math.round(Number(t) * 100) : Number.NaN;
}

/** The skeleton of the partners list. */
export function PartnersSkeleton() {
  return (
    <div className="grid gap-3 border border-border p-4">
      {[0, 1, 2].map((i) => (
        <div key={i} className="flex items-center justify-between gap-4">
          <Skeleton className={`h-4 ${skeletonWidth(i)}`} />
          <Skeleton className="h-4 w-14" />
        </div>
      ))}
    </div>
  );
}

/** The partners as everyone but the owner sees them. */
function PartnersRead({ set }: { set: PartnerSet }) {
  if (set.partners.length === 0) {
    return (
      <div className="border border-border">
        <EmptyState icon={Handshake} title="No partners yet" text="The owner chooses the partners here. Expenses are then split between them." />
      </div>
    );
  }
  return (
    <ul className="grid border border-border" aria-label="Partners">
      {set.partners.map((p) => (
        <li key={p.id} className="flex min-h-12 items-center justify-between gap-4 border-b border-border px-4 last:border-b-0">
          <span className="flex min-w-0 items-center gap-2.5 text-sm text-foreground">
            <UserAvatar name={p.name} src={null} className="size-7 shrink-0 text-[0.65rem]" />
            {p.name}
            {p.role ? <span className="text-xs text-muted-foreground">{ROLE[p.role] ?? p.role}</span> : null}
          </span>
          <span className="text-sm tabular-nums text-foreground">{shareWords(p.share_bp)}</span>
        </li>
      ))}
    </ul>
  );
}

/**
 * The owner's partners: who they are and how they share, saved together with a fresh code. Equal shares split each
 * expense by head; set shares by the percentages, which must add to 100.
 */
function PartnersEditor({ set }: { set: PartnerSet }) {
  const [equal, setEqual] = useState(set.equal);
  // A partner removed from the team cannot be kept: they are named below and stop being a partner on the next save.
  const gone = set.partners.filter((p) => p.staff_id === "");
  const [rows, setRows] = useState<Row[]>(() =>
    set.partners.filter((p) => p.staff_id !== "").map((p) => ({ staff_id: p.staff_id, name: p.name, role: p.role, share: String(p.share_bp / 100) })),
  );
  const save = useSavePartners();
  // A double tap sends one save.
  const saving = useRef(false);
  const fields = save.error instanceof ApiError ? (save.error.fields ?? {}) : {};
  const stale = save.error instanceof ApiError && save.error.code === "STALE_VERSION";
  const people = (set.people ?? []).filter((p) => !rows.some((r) => r.staff_id === p.id));
  const shares = equal ? equalShares(rows.length) : rows.map((r) => toBP(r.share));
  const total = shares.reduce((a, b) => a + (Number.isNaN(b) ? 0 : b), 0);
  const adds = equal || rows.length === 0 || (total === 10000 && !shares.some(Number.isNaN));

  const change = (next: Row[]) => {
    if (save.error) save.reset();
    setRows(next);
  };
  const submit = () => {
    if (saving.current) return;
    saving.current = true;
    save.mutate(
      { revision: set.revision, equal, partners: rows.map((r, i) => ({ staff_id: r.staff_id, share_bp: equal ? 0 : shares[i] })) },
      // A saved set comes back with a new revision, which draws this editor afresh; only a refusal allows another tap.
      { onError: () => (saving.current = false) },
    );
  };

  return (
    <div className="grid max-w-xl gap-4">
      <ChoiceToggle
        label="How the partners share"
        options={MODES}
        value={equal ? "equal" : "set"}
        onChange={(v) => {
          if (save.error) save.reset();
          setEqual(v === "equal");
        }}
      />
      <p className="text-sm text-muted-foreground">
        {equal ? "Each expense is split by head: three partners pay a third each, to the paisa." : "Each expense is split by these shares, which must add to 100%."}
      </p>
      {rows.length === 0 ? <p className="text-sm text-muted-foreground">No partners yet. Add the first from the team below.</p> : null}
      {gone.length > 0 ? (
        <p className="text-sm text-muted-foreground">
          {gone.map((p) => p.name).join(", ")} {gone.length === 1 ? "is" : "are"} no longer in the team, so {gone.length === 1 ? "stops" : "stop"} being a partner when you save.
        </p>
      ) : null}
      <ul className="grid border border-border empty:hidden" aria-label="Partners">
        {rows.map((r, i) => (
          <li key={r.staff_id} className="grid gap-1 border-b border-border px-4 py-2 last:border-b-0">
            <div className="flex min-h-11 items-center justify-between gap-3">
              <span className="flex min-w-0 items-center gap-2.5 text-sm text-foreground">
                <UserAvatar name={r.name} src={null} className="size-7 shrink-0 text-[0.65rem]" />
                {r.name}
                {r.role ? <span className="text-xs text-muted-foreground">{ROLE[r.role] ?? r.role}</span> : null}
              </span>
              <span className="flex items-center gap-2">
                {equal ? (
                  <span className="text-sm tabular-nums text-foreground">{shareWords(shares[i])}</span>
                ) : (
                  <span className="flex items-center gap-1">
                    <Input
                      aria-label={`${r.name}'s share in percent`}
                      inputMode="decimal"
                      value={r.share}
                      onChange={(e) => change(rows.map((x, j) => (j === i ? { ...x, share: e.target.value } : x)))}
                      aria-invalid={Boolean(fields[`partners.${i}`]) || undefined}
                      className="h-11 w-20 text-right tabular-nums sm:h-9"
                    />
                    <span className="text-sm text-muted-foreground">%</span>
                  </span>
                )}
                <Button type="button" variant="ghost" className="size-11 sm:size-9" aria-label={`Remove ${r.name} as a partner`} onClick={() => change(rows.filter((_, j) => j !== i))}>
                  <X aria-hidden strokeWidth={1.5} />
                </Button>
              </span>
            </div>
            {fields[`partners.${i}`] ? <p role="alert" className="text-xs text-danger">{fields[`partners.${i}`]}</p> : null}
          </li>
        ))}
      </ul>
      {!equal && rows.length > 0 ? (
        <p className={adds ? "text-sm text-muted-foreground" : "text-sm text-danger"}>
          {shares.some(Number.isNaN)
            ? "Give each partner a share, like 50 or 33.5."
            : adds
              ? "Adds to 100%."
              : `Adds to ${shareWords(total)}, ${total < 10000 ? `${shareWords(10000 - total)} to go` : `${shareWords(total - 10000)} too much`}.`}
        </p>
      ) : null}
      {people.length > 0 ? (
        <PxSelect
          label="Add a partner"
          value=""
          placeholder="Add a partner from the team"
          items={people.map((p) => ({ value: p.id, label: p.name, description: ROLE[p.role] ?? p.role }))}
          onChange={(id) => {
            const p = people.find((x) => x.id === id);
            if (p) change([...rows, { staff_id: p.id, name: p.name, role: p.role, share: "" }]);
          }}
          className="sm:max-w-80"
        />
      ) : null}
      {save.error ? (
        <p role="alert" className="text-sm text-danger">
          {stale ? "Someone changed the partners since this page opened. It now shows their change; look again, then save." : fields.partners || errorMessage(save.error)}
        </p>
      ) : null}
      <div className="flex flex-wrap items-center gap-3">
        <Button type="button" className="h-11 px-4 sm:h-9" disabled={save.isPending || !adds} onClick={submit}>
          {save.isPending ? "Saving" : "Save partners"}
        </Button>
        <span className="text-xs text-muted-foreground">Asks for a fresh code first. Past expenses keep the shares they were saved with.</span>
      </div>
    </div>
  );
}

function PastPartners({ past }: { past: Partner[] }) {
  if (past.length === 0) return null;
  return (
    <section aria-labelledby="past-title" className="mt-10 grid max-w-xl gap-2">
      <h2 id="past-title" className="text-sm font-medium text-foreground">Partners before</h2>
      <ul className="grid gap-1.5 text-sm text-muted-foreground">
        {past.map((p) => (
          <li key={p.id} className="flex items-center gap-2">
            <UserAvatar name={p.name} src={null} className="size-6 shrink-0 text-[0.6rem]" />
            <span>
              {p.name}
              {p.left_at ? `, until ${formatDateIst(new Date(p.left_at))}` : ""}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}

/**
 * Partners (Phase 9a): the people who own NORAVÉ and share its costs. Only the owner chooses them and their shares;
 * admins, finance and the partners themselves read them. Expenses (9b) are split between them.
 */
export function PartnersView() {
  const { can } = useSession();
  const owner = can("partners.manage");
  const q = usePartners();
  return (
    <>
      <PageHeader title="Partners" description="The people who own NORAVÉ and share its costs. Every expense is split between them." />
      {!owner ? <p className="mb-4 text-sm text-muted-foreground">Only the owner chooses the partners and their shares.</p> : null}
      {q.isPending ? (
        <PartnersSkeleton />
      ) : q.error ? (
        <div className="border border-border">
          <LoadFailed icon={Handshake} title="The partners did not load" error={q.error} onRetry={() => void q.refetch()} />
        </div>
      ) : (
        <>
          {owner ? <PartnersEditor key={q.data.revision} set={q.data} /> : <PartnersRead set={q.data} />}
          <PastPartners past={q.data.past} />
        </>
      )}
    </>
  );
}
