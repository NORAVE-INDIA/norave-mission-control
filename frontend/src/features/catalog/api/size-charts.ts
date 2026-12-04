import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend, noContent } from "@/lib/api/client";

/** Size charts (Phase 4, step 4a): shared by many products, live when saved. */
export const sizeChartSchema = z.object({
  id: z.string(),
  name: z.string(),
  kind: z.enum(["hats", "caps", "boots", "belts", "full_sleeve", "half_sleeve", "vests", "lowers", "other"]),
  columns: z.array(z.string()),
  rows: z.array(z.array(z.string())),
  note: z.string(),
  version: z.number(),
  products: z.number(),
  live_products: z.number(),
  updated_by_name: z.string(),
  updated_at: z.string(),
});
export type SizeChart = z.infer<typeof sizeChartSchema>;
export type ChartKind = SizeChart["kind"];

export const chartUserSchema = z.object({ id: z.string(), name: z.string(), status: z.string() });
export type ChartUser = z.infer<typeof chartUserSchema>;

export type SizeChartInput = Pick<SizeChart, "name" | "kind" | "columns" | "rows" | "note"> & { version: number };

export const sizeChartKeys = {
  all: ["catalog", "size-charts"] as const,
  list: () => [...sizeChartKeys.all, "list"] as const,
  users: (id: string) => [...sizeChartKeys.all, "users", id] as const,
};

export function useSizeCharts() {
  return useQuery({
    queryKey: sizeChartKeys.list(),
    queryFn: ({ signal }) => apiGet("/v1/size-charts", z.object({ items: z.array(sizeChartSchema) }), signal),
    staleTime: 30_000,
  });
}

/** The products using a chart, linked or in an unpublished draft. */
export function useSizeChartUsers(id: string, enabled: boolean) {
  return useQuery({
    queryKey: sizeChartKeys.users(id),
    queryFn: ({ signal }) => apiGet(`/v1/size-charts/${encodeURIComponent(id)}/products`, z.object({ items: z.array(chartUserSchema) }), signal),
    enabled,
  });
}

/** Adds a chart (no id) or saves one over the version the editor read. */
export function useSaveSizeChart() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...body }: SizeChartInput & { id?: string }) =>
      id ? apiSend("PUT", `/v1/size-charts/${encodeURIComponent(id)}`, body, sizeChartSchema) : apiSend("POST", "/v1/size-charts", body, sizeChartSchema),
    onSuccess: (saved) => {
      // The list shows the saved chart at once (a new card closes on save), then reads the counts again.
      // The save answer does not count the products, so a chart keeps its counts until the list is read again.
      qc.setQueryData<{ items: SizeChart[] }>(sizeChartKeys.list(), (old) => {
        if (!old) return old;
        const was = old.items.find((c) => c.id === saved.id);
        const next = was ? { ...saved, products: was.products, live_products: saved.live_products || was.live_products } : saved;
        return { items: [...old.items.filter((c) => c.id !== saved.id), next].sort((a, b) => a.name.localeCompare(b.name)) };
      });
      void qc.invalidateQueries({ queryKey: sizeChartKeys.all });
    },
    // Someone else saved first: read their chart, so Discard shows it and the next save is not refused again.
    onError: () => void qc.invalidateQueries({ queryKey: sizeChartKeys.all }),
  });
}

export function useDeleteSizeChart() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => apiSend("DELETE", `/v1/size-charts/${encodeURIComponent(id)}`, undefined, noContent),
    onSuccess: (_, id) => {
      qc.setQueryData<{ items: SizeChart[] }>(sizeChartKeys.list(), (old) => (old ? { items: old.items.filter((c) => c.id !== id) } : old));
      void qc.invalidateQueries({ queryKey: sizeChartKeys.all });
    },
  });
}
