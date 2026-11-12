export const MEDIA_SIZES = [24, 48, 96] as const;
export type MediaSize = (typeof MEDIA_SIZES)[number];

export const SORTS = ["newest", "oldest", "name"] as const;
export type MediaSort = (typeof SORTS)[number];

export const SORT_LABEL: Record<MediaSort, string> = { newest: "Newest first", oldest: "Oldest first", name: "Name, A to Z" };

export type MediaView = "library" | "trash";

export type MediaFilters = {
  page: number;
  size: MediaSize;
  /** Part of a file name or alt text. */
  q: string;
  sort: MediaSort;
  view: MediaView;
  /** The image open in the detail sheet, if any. */
  asset: string;
};

export const DEFAULT_FILTERS: MediaFilters = { page: 1, size: 24, q: "", sort: "newest", view: "library", asset: "" };

const ID = /^[0-9a-fA-F-]{32,40}$/;

type Reader = { get(name: string): string | null };

/** Reads the filters from the page address. Anything odd falls back to the default. */
export function parseFilters(params: Reader): MediaFilters {
  const page = Number(params.get("page"));
  const size = Number(params.get("size"));
  const sort = params.get("sort");
  const asset = params.get("asset") ?? "";
  return {
    page: Number.isInteger(page) && page >= 1 ? page : 1,
    size: (MEDIA_SIZES as readonly number[]).includes(size) ? (size as MediaSize) : DEFAULT_FILTERS.size,
    q: (params.get("q") ?? "").trim().slice(0, 100),
    sort: (SORTS as readonly string[]).includes(sort ?? "") ? (sort as MediaSort) : DEFAULT_FILTERS.sort,
    view: params.get("view") === "trash" ? "trash" : "library",
    asset: ID.test(asset) ? asset : "",
  };
}

/** The query string for the page address. Defaults are left out so the address stays short. */
export function toSearch(f: MediaFilters): string {
  const p = new URLSearchParams();
  if (f.page !== 1) p.set("page", String(f.page));
  if (f.size !== DEFAULT_FILTERS.size) p.set("size", String(f.size));
  if (f.q) p.set("q", f.q);
  if (f.sort !== DEFAULT_FILTERS.sort) p.set("sort", f.sort);
  if (f.view !== "library") p.set("view", f.view);
  if (f.asset) p.set("asset", f.asset);
  return p.toString();
}

/** The query string for the API. The open image is a page matter and stays out of it. */
export function toApiQuery(f: MediaFilters): string {
  const p = new URLSearchParams({ page: String(f.page), size: String(f.size), sort: f.sort, view: f.view });
  if (f.q) p.set("q", f.q);
  return p.toString();
}

export function hasSearch(f: MediaFilters): boolean {
  return f.q !== "";
}
