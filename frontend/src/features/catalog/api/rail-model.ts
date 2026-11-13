"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiSend, noContent } from "@/lib/api/client";
import { PROCESSING_TIMEOUT_MS } from "@/features/media/api/hooks";
import { putFile } from "@/features/media/lib/put-file";

import { railModelSchema, trendingKeys, type RailModel, type Trending } from "./trending";

/**
 * A clothing rail piece's 3D model (S6g): the file goes straight to storage through a signed link, then the
 * server checks it and the store shows it at once.
 */

const ticketSchema = z.object({ upload_id: z.string(), upload_url: z.string(), headers: z.record(z.string(), z.string()) });

const base = (productId: string) => `/v1/clothing-rail/products/${encodeURIComponent(productId)}/model`;

function useSetModel(productId: string) {
  const qc = useQueryClient();
  return (model: RailModel | null) => {
    const before = qc.getQueryData<Trending>(trendingKeys.detail());
    if (before) qc.setQueryData<Trending>(trendingKeys.detail(), { ...before, clothing: before.clothing.map((i) => (i.product_id === productId ? { ...i, model } : i)) });
  };
}

export function useUploadRailModel(productId: string) {
  const qc = useQueryClient();
  const setModel = useSetModel(productId);
  return useMutation({
    mutationFn: async ({ file, signal, onProgress }: { file: File; signal: AbortSignal; onProgress: (f: number) => void }) => {
      const ticket = await apiSend("POST", `${base(productId)}/upload`, { size_bytes: file.size }, ticketSchema);
      await putFile({ url: ticket.upload_url, headers: ticket.headers, file, signal, onProgress });
      // The server copies the whole file through storage, which can take longer than a normal save.
      return apiSend("PUT", base(productId), { upload_id: ticket.upload_id, filename: file.name }, railModelSchema, { timeoutMs: PROCESSING_TIMEOUT_MS, signal });
    },
    onSuccess: setModel,
    onSettled: () => qc.invalidateQueries({ queryKey: trendingKeys.all }),
  });
}

export function useRemoveRailModel(productId: string) {
  const qc = useQueryClient();
  const setModel = useSetModel(productId);
  return useMutation({
    mutationFn: () => apiSend("DELETE", base(productId), undefined, noContent),
    onSuccess: () => setModel(null),
    onSettled: () => qc.invalidateQueries({ queryKey: trendingKeys.all }),
  });
}
