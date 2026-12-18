import type { ProductFilters } from "../lib/product-filters";

/** Query keys: all, lists, list(filters), details, detail(id) for each kind of thing. */
export const productKeys = {
  all: ["catalog", "products"] as const,
  lists: () => [...productKeys.all, "list"] as const,
  list: (filters: ProductFilters) => [...productKeys.lists(), filters] as const,
  details: () => [...productKeys.all, "detail"] as const,
  detail: (id: string) => [...productKeys.details(), id] as const,
  /** The categories a product is in (E2b). Under products, so a category save or a publish refreshes it. */
  categories: (id: string) => [...productKeys.all, "categories", id] as const,
};

export const collectionKeys = {
  all: ["catalog", "collections"] as const,
  lists: () => [...collectionKeys.all, "list"] as const,
  list: (filters: { view: string; q: string }) => [...collectionKeys.lists(), filters] as const,
  details: () => [...collectionKeys.all, "detail"] as const,
  detail: (id: string) => [...collectionKeys.details(), id] as const,
};

export const subBrandKeys = {
  all: ["catalog", "sub-brands"] as const,
  lists: () => [...subBrandKeys.all, "list"] as const,
  list: () => [...subBrandKeys.lists()] as const,
};

/** Price history and stock log of one variant, paged. */
export const variantKeys = {
  all: ["catalog", "variants"] as const,
  prices: (id: string, page: number, size: number) => [...variantKeys.all, "prices", id, page, size] as const,
  movements: (id: string, page: number, size: number) => [...variantKeys.all, "movements", id, page, size] as const,
  history: (id: string) => [...variantKeys.all, "prices", id] as const,
  stock: (id: string) => [...variantKeys.all, "movements", id] as const,
};
