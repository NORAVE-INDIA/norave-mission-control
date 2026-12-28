import { PAGE_SIZES, type PageSize } from "@/components/shared/pagination";

export const STOCKS = ["all", "ok", "low", "none"] as const;
export type StockFilter = (typeof STOCKS)[number];
export const STOCK_LABEL: Record<StockFilter, string> = { all: "All stock", ok: "In stock", low: "Low stock", none: "No stock" };

/** The side of the store a piece shows on. Men and Women each count everyone's pieces too, as the store does. */
export const FORS = ["all", "men", "women", "everyone"] as const;
export type ForFilter = (typeof FORS)[number];
export const FOR_LABEL: Record<ForFilter, string> = { all: "Both sides", men: "Men's side", women: "Women's side", everyone: "Made for everyone" };

export const SORTS = ["updated", "name", "name_desc", "created", "stock"] as const;
export type ProductSort = (typeof SORTS)[number];
export const SORT_LABEL: Record<ProductSort, string> = {
  updated: "Recently changed",
  name: "Name, A to Z",
  name_desc: "Name, Z to A",
  created: "Newest first",
  stock: "Lowest stock first",
};

export type ProductView = "live" | "trash";

/** Which products the live tabs show: everything, drafts, the ones on the store (active) or archived. */
export const STATUSES = ["all", "draft", "active", "archived"] as const;
export type StatusFilter = (typeof STATUSES)[number];

/** The five tabs on the list, in order. Trash is a view, the others are a status. */
export const TABS = [
  { value: "all", label: "All" },
  { value: "draft", label: "Draft" },
  { value: "active", label: "Published" },
  { value: "archived", label: "Archived" },
  { value: "trash", label: "Trash" },
] as const;
export type TabValue = (typeof TABS)[number]["value"];

export function tabOf(f: Pick<ProductFilters, "view" | "status">): TabValue {
  return f.view === "trash" ? "trash" : f.status;
}

export type ProductFilters = {
  page: number;
  size: PageSize;
  q: string;
  stock: StockFilter;
  /** A sub brand id, or empty for any. */
  sub_brand: string;
  for: ForFilter;
  /** A category id, "none" for the products in no category, or empty for any. */
  collection: string;
  sort: ProductSort;
  view: ProductView;
  status: StatusFilter;
};

export const DEFAULT_FILTERS: ProductFilters = { page: 1, size: 20, q: "", stock: "all", sub_brand: "", for: "all", collection: "", sort: "updated", view: "live", status: "all" };

const ID = /^[0-9a-fA-F-]{32,40}$/;

type Reader = { get(name: string): string | null };

/** Reads the filters from the page address. Anything odd falls back to the default. */
export function parseFilters(params: Reader): ProductFilters {
  const page = Number(params.get("page"));
  const size = Number(params.get("size"));
  const stock = params.get("stock") ?? "";
  const sort = params.get("sort") ?? "";
  const side = params.get("for") ?? "";
  const id = (name: string) => {
    const v = params.get(name) ?? "";
    return ID.test(v) ? v : "";
  };
  return {
    page: Number.isInteger(page) && page >= 1 ? page : 1,
    size: (PAGE_SIZES as readonly number[]).includes(size) ? (size as PageSize) : DEFAULT_FILTERS.size,
    q: (params.get("q") ?? "").trim().slice(0, 100),
    stock: (STOCKS as readonly string[]).includes(stock) ? (stock as StockFilter) : "all",
    sub_brand: id("sub_brand"),
    for: (FORS as readonly string[]).includes(side) ? (side as ForFilter) : "all",
    collection: params.get("collection") === "none" ? "none" : id("collection"),
    sort: (SORTS as readonly string[]).includes(sort) ? (sort as ProductSort) : DEFAULT_FILTERS.sort,
    view: params.get("view") === "trash" ? "trash" : "live",
    status: (STATUSES as readonly string[]).includes(params.get("status") ?? "") ? (params.get("status") as StatusFilter) : "all",
  };
}

/** The query string for the page address. Defaults are left out so the address stays short. */
export function toSearch(f: ProductFilters): string {
  const p = new URLSearchParams();
  if (f.page !== 1) p.set("page", String(f.page));
  if (f.size !== DEFAULT_FILTERS.size) p.set("size", String(f.size));
  if (f.q) p.set("q", f.q);
  if (f.stock !== "all") p.set("stock", f.stock);
  if (f.sub_brand) p.set("sub_brand", f.sub_brand);
  if (f.for !== "all") p.set("for", f.for);
  if (f.collection) p.set("collection", f.collection);
  if (f.sort !== DEFAULT_FILTERS.sort) p.set("sort", f.sort);
  if (f.view !== "live") p.set("view", f.view);
  if (f.status !== "all") p.set("status", f.status);
  return p.toString();
}

/** The query string for the API. Every value is sent so the server never guesses. */
export function toApiQuery(f: ProductFilters): string {
  const p = new URLSearchParams({ page: String(f.page), size: String(f.size), stock: f.stock, sort: f.sort, view: f.view, status: f.view === "trash" ? "all" : f.status });
  if (f.q) p.set("q", f.q);
  if (f.sub_brand) p.set("sub_brand", f.sub_brand);
  if (f.for !== "all") p.set("for", f.for);
  if (f.collection) p.set("collection", f.collection);
  return p.toString();
}

/** True when anything narrows the list, so "No products match" can offer Clear filters. */
export function hasFilters(f: ProductFilters): boolean {
  return !!(f.q || f.stock !== "all" || f.sub_brand || f.for !== "all" || f.collection);
}
