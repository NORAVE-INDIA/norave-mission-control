import { PAGE_SIZES, type PageSize } from "@/components/shared/pagination";

export type AuditFilters = {
  page: number;
  size: PageSize;
  /** Part of a person's name. */
  actor: string;
  /** One action, for example team.role_changed. Empty means any. */
  action: string;
  /** Dates like 2026-11-12, India time. */
  from: string;
  to: string;
};

export const DEFAULT_FILTERS: AuditFilters = { page: 1, size: 20, actor: "", action: "", from: "", to: "" };

const DATE = /^\d{4}-\d{2}-\d{2}$/;

type Reader = { get(name: string): string | null };

/** Reads the filters from the page address. Anything odd falls back to the default. */
export function parseFilters(params: Reader): AuditFilters {
  const page = Number(params.get("page"));
  const size = Number(params.get("size"));
  const date = (name: string) => {
    const v = params.get(name) ?? "";
    return DATE.test(v) ? v : "";
  };
  return {
    page: Number.isInteger(page) && page >= 1 ? page : 1,
    size: (PAGE_SIZES as readonly number[]).includes(size) ? (size as PageSize) : DEFAULT_FILTERS.size,
    actor: (params.get("actor") ?? "").slice(0, 100),
    action: (params.get("action") ?? "").slice(0, 60),
    from: date("from"),
    to: date("to"),
  };
}

/** The query string for the page address. Defaults are left out so the address stays short. */
export function toSearch(f: AuditFilters): string {
  const p = new URLSearchParams();
  if (f.page !== 1) p.set("page", String(f.page));
  if (f.size !== DEFAULT_FILTERS.size) p.set("size", String(f.size));
  if (f.actor) p.set("actor", f.actor);
  if (f.action) p.set("action", f.action);
  if (f.from) p.set("from", f.from);
  if (f.to) p.set("to", f.to);
  return p.toString();
}

/** The query string for the API. */
export function toApiQuery(f: AuditFilters): string {
  const p = new URLSearchParams({ page: String(f.page), size: String(f.size) });
  for (const k of ["actor", "action", "from", "to"] as const) if (f[k]) p.set(k, f[k]);
  return p.toString();
}

export function hasFilters(f: AuditFilters): boolean {
  return !!(f.actor || f.action || f.from || f.to);
}

export function dateRangeBackwards(f: AuditFilters): boolean {
  return !!f.from && !!f.to && f.to < f.from;
}
