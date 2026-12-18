"use client";

import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { apiGet, apiSend, noContent } from "@/lib/api/client";

import { collectionKeys, productKeys } from "./keys";
import { collectionListSchema, collectionSchema, productCategoriesSchema, type Collection, type CollectionSummary } from "./collection-schemas";

const enc = encodeURIComponent;

export type CollectionView = "live" | "trash";

export function useCollections(view: CollectionView, q: string, enabled = true) {
  return useQuery({
    queryKey: collectionKeys.list({ view, q }),
    queryFn: ({ signal }) => apiGet(`/v1/collections?${new URLSearchParams({ view, ...(q ? { q } : {}) })}`, collectionListSchema, signal),
    enabled,
  });
}

export function useCollection(id: string) {
  return useQuery({
    queryKey: collectionKeys.detail(id),
    queryFn: ({ signal }) => apiGet(`/v1/collections/${enc(id)}`, collectionSchema, signal),
    refetchOnWindowFocus: false,
  });
}

export function storeCollection(qc: QueryClient, c: Collection) {
  qc.setQueryData(collectionKeys.detail(c.id), c);
  // Product pages list the collections they are in, and the product list filters by collection.
  return Promise.all([qc.invalidateQueries({ queryKey: collectionKeys.lists() }), qc.invalidateQueries({ queryKey: productKeys.all })]);
}

export function useCreateCollection() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (name: string) => apiSend("POST", "/v1/collections", { name }, collectionSchema),
    onSuccess: (c) => storeCollection(qc, c),
  });
}

export type CollectionPatch = { version: number } & Record<string, unknown>;

export function useUpdateCollection(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CollectionPatch) => apiSend("PATCH", `/v1/collections/${enc(id)}`, body, collectionSchema),
    onSuccess: (c) => storeCollection(qc, c),
  });
}

/** Cover, products: saved at once, answer is the whole collection. */
export function useSetCollectionProducts(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (productIds: string[]) => apiSend("PUT", `/v1/collections/${enc(id)}/products`, { product_ids: productIds }, collectionSchema),
    onSuccess: (c) => storeCollection(qc, c),
  });
}

export function useDeleteCollection() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => apiSend("DELETE", `/v1/collections/${enc(id)}`, undefined, noContent),
    onSuccess: () => qc.invalidateQueries({ queryKey: collectionKeys.all }),
  });
}

export function useRestoreCollection() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, slug }: { id: string; slug?: string }) => apiSend("POST", `/v1/collections/${enc(id)}/restore`, slug ? { slug } : undefined, collectionSchema),
    onSuccess: (c) => storeCollection(qc, c),
  });
}

/**
 * Saves the order of the live collections. The list on screen is changed first (optimistic) and
 * put back if the server refuses. A changed list (409 STALE_ORDER) is reloaded by the caller.
 */
export function useReorderCollections(view: CollectionView, q: string) {
  const qc = useQueryClient();
  const key = collectionKeys.list({ view, q });
  return useMutation({
    mutationFn: (ids: string[]) => apiSend("PUT", "/v1/collections/order", { ids }, noContent),
    onMutate: async (ids) => {
      await qc.cancelQueries({ queryKey: collectionKeys.lists() });
      const before = qc.getQueryData<{ items: CollectionSummary[] }>(key);
      if (before) {
        const byId = new Map(before.items.map((c) => [c.id, c]));
        qc.setQueryData(key, { items: ids.map((id) => byId.get(id)).filter((c): c is CollectionSummary => c !== undefined) });
      }
      return { before };
    },
    onError: (_e, _ids, ctx) => {
      if (ctx?.before) qc.setQueryData(key, ctx.before);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: collectionKeys.lists() }),
  });
}

/** Every category with this product's place in it (E2b). */
export function useProductCategories(productId: string) {
  return useQuery({
    queryKey: productKeys.categories(productId),
    queryFn: ({ signal }) => apiGet(`/v1/products/${enc(productId)}/categories`, productCategoriesSchema, signal),
  });
}

/** Puts the product in a category (at its end) or takes it out, from the product page. */
export function useSetProductCategory(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ collectionId, on }: { collectionId: string; on: boolean }) =>
      apiSend(on ? "PUT" : "DELETE", `/v1/products/${enc(productId)}/categories/${enc(collectionId)}`, undefined, productCategoriesSchema),
    onSuccess: (list) => {
      qc.setQueryData(productKeys.categories(productId), list);
      // The category's own page and the list show the new member too.
      return qc.invalidateQueries({ queryKey: collectionKeys.all });
    },
    // A refused change may mean the category moved on elsewhere, so read it again.
    onError: () => qc.invalidateQueries({ queryKey: productKeys.categories(productId) }),
  });
}
