"use client";

import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";

import type { Side } from "@/components/shared/side-tabs";
import { apiGet, apiSend, noContent } from "@/lib/api/client";

import { toApiQuery, type ProductFilters } from "../lib/product-filters";
import { productCategoriesSchema } from "./collection-schemas";
import { collectionKeys, productKeys, subBrandKeys } from "./keys";
import { productListSchema, productSchema, subBrandListSchema, subBrandSchema, type LookbookInput, type Product, type ProductList } from "./schemas";

const enc = encodeURIComponent;

/** The previous page stays while the next loads, but only inside the same tab (live or trash). */
export function keepWithinView(view: ProductFilters["view"], previous: ProductList | undefined, previousQuery: { queryKey: readonly unknown[] } | undefined): ProductList | undefined {
  const before = previousQuery?.queryKey[3] as { view?: string } | undefined;
  return before?.view === view ? previous : undefined;
}

export function useProducts(filters: ProductFilters, enabled: boolean) {
  return useQuery({
    queryKey: productKeys.list(filters),
    queryFn: ({ signal }) => apiGet(`/v1/products?${toApiQuery(filters)}`, productListSchema, signal),
    enabled,
    placeholderData: (previous, previousQuery) => keepWithinView(filters.view, previous, previousQuery),
  });
}

export function useProduct(id: string) {
  return useQuery({
    queryKey: productKeys.detail(id),
    queryFn: ({ signal }) => apiGet(`/v1/products/${enc(id)}`, productSchema, signal),
    // The person's unsaved text lives in the form, so a background reload never needs to run.
    refetchOnWindowFocus: false,
  });
}

/** Fetches the product again, now, and puts it in the cache. Used by "Reload" when someone else changed it. */
export function reloadProduct(qc: QueryClient, id: string) {
  return qc.fetchQuery({ queryKey: productKeys.detail(id), queryFn: ({ signal }) => apiGet(`/v1/products/${enc(id)}`, productSchema, signal), staleTime: 0 });
}

/** Puts a product the server sent back into the cache and refreshes the lists that show it. */
export function storeProduct(qc: QueryClient, product: Product) {
  qc.setQueryData(productKeys.detail(product.id), product);
  return qc.invalidateQueries({ queryKey: productKeys.lists() });
}

/** Reloads one product and the lists after a change whose answer is not the whole product. */
export function refreshProduct(qc: QueryClient, id: string) {
  return Promise.all([qc.invalidateQueries({ queryKey: productKeys.detail(id) }), qc.invalidateQueries({ queryKey: productKeys.lists() })]);
}

export type NewProduct = { name: string; sku_prefix?: string; sub_brand_id?: string; categories?: string[]; sell_state?: string; made_for?: string };

/**
 * Makes a draft, then (E2e) puts it in the chosen categories and sets who it is for and how it is sold. The product exists once the
 * first call answers, so a later step that is refused is reported in `missed`, never thrown.
 */
export function useCreateProduct() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ categories = [], sell_state, made_for, ...body }: NewProduct) => {
      let product = await apiSend("POST", "/v1/products", body, productSchema);
      const missed: string[] = [];
      for (const id of categories) {
        await apiSend("PUT", `/v1/products/${enc(product.id)}/categories/${enc(id)}`, undefined, productCategoriesSchema).catch(() => missed.push(id));
      }
      const facts = { ...(sell_state && sell_state !== product.sell_state ? { sell_state } : {}), ...(made_for && made_for !== product.made_for ? { made_for } : {}) };
      if (Object.keys(facts).length > 0) {
        product = await apiSend("PATCH", `/v1/products/${enc(product.id)}`, { version: product.version, ...facts }, productSchema).catch(() => {
          missed.push(...Object.keys(facts));
          return product;
        });
      }
      return { product, missed };
    },
    onSuccess: ({ product }, { categories = [] }) => {
      if (categories.length) void qc.invalidateQueries({ queryKey: collectionKeys.all });
      return storeProduct(qc, product);
    },
  });
}

/** The fields the Save bar sends, plus the version it started from. */
export type ProductPatch = { version: number } & Record<string, unknown>;

export function useUpdateProduct(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: ProductPatch) => apiSend("PATCH", `/v1/products/${enc(id)}`, body, productSchema),
    onSuccess: (p) => storeProduct(qc, p),
  });
}

/** Images save at once. The answer is the whole product. */
export function useSetImages(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (assetIds: string[]) => apiSend("PUT", `/v1/products/${enc(id)}/images`, { asset_ids: assetIds }, productSchema),
    onSuccess: (p) => storeProduct(qc, p),
  });
}

/** The lookbook switch and looks save at once. The answer is the whole product. */
export function useSetLookbook(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: LookbookInput) => apiSend("PUT", `/v1/products/${enc(id)}/lookbook`, input, productSchema),
    onSuccess: (p) => storeProduct(qc, p),
  });
}

export function useDeleteProduct() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => apiSend("DELETE", `/v1/products/${enc(id)}`, undefined, noContent),
    onSuccess: (_, id) => Promise.all([refreshProduct(qc, id), qc.invalidateQueries({ queryKey: collectionKeys.all }), qc.invalidateQueries({ queryKey: subBrandKeys.all })]),
  });
}

export function useRestoreProduct() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, slug }: { id: string; slug?: string }) => apiSend("POST", `/v1/products/${enc(id)}/restore`, slug ? { slug } : undefined, productSchema),
    onSuccess: (p) => Promise.all([storeProduct(qc, p), qc.invalidateQueries({ queryKey: collectionKeys.all })]),
  });
}

export function useDuplicateProduct() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => apiSend("POST", `/v1/products/${enc(id)}/duplicate`, undefined, productSchema),
    onSuccess: (p) => storeProduct(qc, p),
  });
}

/**
 * The other store's own version of a piece that comes in different sizes there: a draft copy without sizes, put in the
 * same categories. A category that refuses is counted in `missed`, never thrown, as the version exists by then.
 */
export function useMakeSideVersion() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, side, categories }: { id: string; side: Side; categories: string[] }) => {
      const made = await apiSend("POST", `/v1/products/${enc(id)}/duplicate?for=${side}`, undefined, productSchema);
      let missed = 0;
      for (const c of categories) await apiSend("PUT", `/v1/products/${enc(made.id)}/categories/${enc(c)}`, undefined, productCategoriesSchema).catch(() => missed++);
      return { product: made, missed };
    },
    onSuccess: ({ product }, { categories }) => {
      if (categories.length) void qc.invalidateQueries({ queryKey: collectionKeys.all });
      return storeProduct(qc, product);
    },
  });
}

// ---------- sub brands ----------

export function useSubBrands() {
  return useQuery({ queryKey: subBrandKeys.list(), queryFn: ({ signal }) => apiGet("/v1/sub-brands", subBrandListSchema, signal), staleTime: 60_000 });
}

export function useCreateSubBrand() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (name: string) => apiSend("POST", "/v1/sub-brands", { name }, subBrandSchema),
    onSuccess: () => qc.invalidateQueries({ queryKey: subBrandKeys.all }),
  });
}
