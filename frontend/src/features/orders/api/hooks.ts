"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import type { DownloadFormat } from "@/components/shared/download-menu";
import { productKeys } from "@/features/catalog/api/keys";
import { newsKeys } from "@/features/news/api/hooks";
import { apiDownload, apiGet, apiSend, saveDownload } from "@/lib/api/client";

import { answeredSchema, bookManySchema, type BookManyResult, cancelledSchema, courierChoiceSchema, countsSchema, todaySchema, dispatchManySchema, doneSchema, movedSchema, orderDetailSchema, orderPageSchema, packManySchema, returnCheckedSchema, returnPickupSchema, returnSettledSchema, returnPiecesSchema, trackingMatchSchema } from "./schemas";

export const orderKeys = {
  all: ["orders"] as const,
  lists: () => [...orderKeys.all, "list"] as const,
  list: (query: string) => [...orderKeys.lists(), query] as const,
  batch: (batchId: string, page: number, size: number) => [...orderKeys.lists(), "batch", batchId, page, size] as const,
  details: () => [...orderKeys.all, "detail"] as const,
  detail: (id: string) => [...orderKeys.details(), id] as const,
  counts: () => [...orderKeys.all, "counts"] as const,
  today: () => [...orderKeys.all, "today"] as const,
};

/** The server gives these routes up to 55 seconds (a refund, many orders, Shiprocket), so the browser waits longer
 * than its usual 10, never giving up while the work goes on. */
const LONG = { timeoutMs: 60_000 };

/** How many orders are in each state, for the tabs. */
export function useOrderCounts() {
  return useQuery({ queryKey: orderKeys.counts(), queryFn: ({ signal }) => apiGet("/v1/orders/counts", countsSchema, signal) });
}

/** Today's orders and money, the queue, late, long on the road and refunds: Needs you and the Sales card's refunds line. */
export function useOrdersToday(enabled: boolean) {
  return useQuery({ queryKey: orderKeys.today(), queryFn: ({ signal }) => apiGet("/v1/orders/today", todaySchema, signal), enabled });
}

export type ShipBody = { courier: string; tracking: string; charge_paise: number | null; version: number };
export type TrackingBody = { courier: string; tracking: string; reason: string; version: number };

/** One step of pack and dispatch (S10a1-1): pack, ship, deliver or tracking. Every list, count and the order refresh after it. */
export function useOrderStep<B>(step: "pack" | "ship" | "deliver" | "tracking" | "address" | "send-again" | "came-back/undo") {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: B }) => apiSend("POST", `/v1/orders/${encodeURIComponent(id)}/${step}`, body, movedSchema),
    onSettled: () => qc.invalidateQueries({ queryKey: orderKeys.all }),
  });
}

/** The box of an order as packed (13b-3b): what it weighs and its size, in grams and centimetres. */
export type BoxBody = { weight_g: number; length_cm: number; width_cm: number; height_cm: number };

/** Correct the box of an order already packed (13b-3b). */
export function useSetBox() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: BoxBody }) => apiSend("PUT", `/v1/orders/${encodeURIComponent(id)}/box`, body, doneSchema),
    onSettled: () => qc.invalidateQueries({ queryKey: orderKeys.all }),
  });
}

/** Add or replace the packing photo of an order (13b-3b), sent as a file already made small in the browser. */
export function useAddBoxPhoto() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, photo }: { id: string; photo: Blob }) => {
      const form = new FormData();
      form.append("file", photo, "box.jpg");
      // A photo over a slow phone connection needs longer than the usual 10 seconds.
      return apiSend("POST", `/v1/orders/${encodeURIComponent(id)}/box/photo`, form, doneSchema, LONG);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: orderKeys.all }),
  });
}

/** Hold, release or a team note on an order (13b-2a), "the shopper kept the order" on a request to cancel (S10a1-2), and
 * "It is right" on an address the check flagged (5a1). */
export function useOrderAction<B>(action: "hold" | "release" | "notes" | "keep" | "came-back" | "address-check/fine") {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: B }) => apiSend("POST", `/v1/orders/${encodeURIComponent(id)}/${action}`, body, doneSchema),
    onSettled: () => qc.invalidateQueries({ queryKey: orderKeys.all }),
  });
}

/** Approve a return or exchange, or refuse it with words the shopper reads (5b2). */
export function useAnswerReturn() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, number, body }: { id: string; number: string; body: { action: "approve" | "refuse"; reason?: string } }) =>
      apiSend("POST", `/v1/orders/${encodeURIComponent(id)}/returns/${encodeURIComponent(number)}`, body, answeredSchema),
    // An answered request leaves the Blinking Dot, so the news list is asked again too.
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: orderKeys.all });
      void qc.invalidateQueries({ queryKey: newsKeys.all });
    },
  });
}

/** The return pickup (5b3): book it with Shiprocket, type one booked by hand, or ask Shiprocket again. */
export function useReturnPickup(step: "book" | "by-hand" | "again") {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, number, body }: { id: string; number: string; body?: { courier: string; tracking: string; pickup_on: string } }) =>
      apiSend(
        "POST",
        `/v1/orders/${encodeURIComponent(id)}/returns/${encodeURIComponent(number)}/pickup${step === "book" ? "" : `/${step}`}`,
        body ?? {},
        returnPickupSchema,
        LONG,
      ),
    // A booked or asked again pickup leaves the Blinking Dot, so the news list is asked again too.
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: orderKeys.all });
      void qc.invalidateQueries({ queryKey: newsKeys.all });
    },
  });
}

/** Check in pieces of a returned line (5b4): fine goes back in stock, not fine stays out with why, a note and a photo
 * already made small. key is one per opened check, so a second tap or a retry counts nothing twice. */
export type ReturnCheckBody = { line: string; outcome: "fine" | "not_fine"; quantity: number; why: string; note: string; key: string };
export function useCheckReturnPiece() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, number, body, photo }: { id: string; number: string; body: ReturnCheckBody; photo?: Blob }) => {
      const form = new FormData();
      for (const [k, v] of Object.entries(body)) form.append(k, String(v));
      if (photo) form.append("file", photo, "piece.jpg");
      // A photo over a slow phone connection needs longer than the usual 10 seconds.
      return apiSend("POST", `/v1/orders/${encodeURIComponent(id)}/returns/${encodeURIComponent(number)}/checks`, form, returnCheckedSchema, LONG);
    },
    // A checked arrival leaves the Blinking Dot, and stock changed, so those lists are asked again too.
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: orderKeys.all });
      void qc.invalidateQueries({ queryKey: newsKeys.all });
      void qc.invalidateQueries({ queryKey: productKeys.all });
    },
  });
}

/** Settles a return that is back and checked in (5b5). A refund goes to its own route, which asks for a fresh code
 * (the dialog opens by itself); the store may refund, so it waits as long as a refund does. */
export type SettleBody = { lines: { line: string; outcome: "refund" | "new_size" | "send_back" }[]; send_back_reason: string };
export function useSettleReturn() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, number, body, refund }: { id: string; number: string; body: SettleBody; refund: boolean }) =>
      apiSend("POST", `/v1/orders/${encodeURIComponent(id)}/returns/${encodeURIComponent(number)}/${refund ? "refund" : "settle"}`, body, returnSettledSchema, LONG),
    // A new exchange order and a refund are news, and stock may change, so those lists are asked again too.
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: orderKeys.all });
      void qc.invalidateQueries({ queryKey: newsKeys.all });
    },
  });
}

/** The pieces of a scanned barcode still to check in (5b4). */
export function findReturnPieces(code: string, signal?: AbortSignal) {
  return apiGet(`/v1/orders/return-pieces?code=${encodeURIComponent(code)}`, returnPiecesSchema, signal);
}

/** The couriers for a packed order (5a2), asked of Shiprocket each time the Book part opens; never retried on its own,
 * so a Shiprocket that is down answers once with why. */
export function useCourierChoice(id: string, enabled: boolean) {
  return useQuery({
    queryKey: [...orderKeys.detail(id), "couriers"] as const,
    queryFn: ({ signal }) => apiGet(`/v1/orders/${encodeURIComponent(id)}/shiprocket/couriers`, courierChoiceSchema, signal, { timeoutMs: 30_000 }),
    enabled,
    retry: false,
    staleTime: 60_000,
  });
}

/** Book with Shiprocket (5a2), ask for its pickup again, or cancel a booking the order did not leave with. Booking
 * makes up to six calls to Shiprocket, so it may take longer than the usual 10 seconds. */
export function useBookingStep<B>(step: "book" | "pickup" | "cancel") {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: B }) =>
      apiSend("POST", `/v1/orders/${encodeURIComponent(id)}/shiprocket/${step}`, body, movedSchema.or(doneSchema), LONG),
    onSettled: () => qc.invalidateQueries({ queryKey: orderKeys.all }),
  });
}

/** One page of orders. `query` is the address part from ordersQuery. */
export function useOrders(query: string) {
  return useQuery({
    queryKey: orderKeys.list(query),
    queryFn: ({ signal }) => apiGet(`/v1/orders?${query}`, orderPageSchema, signal),
    placeholderData: (previous) => previous,
  });
}

/** One page of the orders holding pieces of a batch. */
export function useBatchOrders(batchId: string, page: number, size: number, enabled = true) {
  return useQuery({
    queryKey: orderKeys.batch(batchId, page, size),
    queryFn: ({ signal }) => apiGet(`/v1/batches/${encodeURIComponent(batchId)}/orders?page=${page}&size=${size}`, orderPageSchema, signal),
    placeholderData: (previous) => previous,
    enabled,
  });
}

/** One order in full. */
export function useOrder(id: string | null) {
  return useQuery({
    queryKey: orderKeys.detail(id ?? ""),
    queryFn: ({ signal }) => apiGet(`/v1/orders/${encodeURIComponent(id ?? "")}`, orderDetailSchema, signal),
    enabled: id !== null,
  });
}

/** Cancels a paid order and refunds it in full. The API asks for a fresh code or password first; asking twice never refunds twice. */
export function useCancelOrder() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, reason }: { id: string; reason: string }) => apiSend("POST", `/v1/orders/${encodeURIComponent(id)}/cancel`, { reason }, cancelledSchema, LONG),
    onSettled: () => qc.invalidateQueries({ queryKey: orderKeys.all }),
  });
}

/** Batch day (13b-4): packs the chosen orders into the same kind of box, each on its own; answers each one's outcome. */
export function usePackMany() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { orders: { id: string; version: number }[]; box: BoxBody }) => apiSend("POST", "/v1/orders/pack-many", body, packManySchema, LONG),
    onSettled: () => qc.invalidateQueries({ queryKey: orderKeys.all }),
  });
}

/** Batch day (13b-4): saves the invoices, or the box labels, of many orders as one file to print. */
export function usePrintTogether() {
  return useMutation({
    mutationFn: async ({ what, ids }: { what: "invoices" | "handover" | LabelSheet; ids: string[] }) => {
      const list = encodeURIComponent(ids.join(","));
      const path = what === "invoices" ? `/v1/orders/invoices-together?ids=${list}` : what === "handover" ? `/v1/orders/handover?ids=${list}` : `/v1/orders/labels-together?ids=${list}&sheet=${what}`;
      saveDownload(await apiDownload(path));
    },
  });
}

/** Batch day (13b-4b): saves the chosen packed orders as Shiprocket's bulk order file. */
export function useShiprocketFile() {
  return useMutation({ mutationFn: async (ids: string[]) => saveDownload(await apiDownload(`/v1/orders/shiprocket-file?ids=${encodeURIComponent(ids.join(","))}`)) });
}

/** Batch day (13b-4c): reads Shiprocket's file or pasted lines and matches each order to its tracking number. Changes nothing. */
export function useMatchTracking() {
  return useMutation({ mutationFn: (text: string) => apiSend("POST", "/v1/orders/tracking-match", { text }, trackingMatchSchema) });
}

/** Batch day (13b-4c): dispatches the matched orders with Shiprocket, each on its own; answers each one's outcome. */
export function useDispatchMany() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (orders: { id: string; version: number; tracking: string }[]) => apiSend("POST", "/v1/orders/dispatch-many", { orders }, dispatchManySchema, LONG),
    onSettled: () => qc.invalidateQueries({ queryKey: orderKeys.all }),
  });
}

/** Batch day (5a3): books the chosen packed orders with Shiprocket's pick, round after round until none are left or
 * Shiprocket can book no more now. `onProgress` hears how many were tried so far. */
export function useBookMany() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ orders, onProgress }: { orders: { id: string; version: number }[]; onProgress?: (tried: number) => void }) => {
      const results: BookManyResult[] = [];
      let todo = orders;
      let left: string[] = [];
      let stopped = "";
      while (todo.length > 0) {
        const round = await apiSend("POST", "/v1/orders/book-many", { orders: todo }, bookManySchema, LONG);
        results.push(...round.orders);
        onProgress?.(results.length);
        left = round.left;
        stopped = round.stopped ?? "";
        // A round that tried nothing would loop for ever; the server always tries one, so this only guards.
        if (stopped || round.orders.length === 0) break;
        todo = todo.filter((o) => left.includes(o.id));
      }
      return { results, left, stopped };
    },
    onSettled: () => qc.invalidateQueries({ queryKey: orderKeys.all }),
  });
}

/** Refunds in full an order that left us and came back, or was lost (13b-3d). Asks for a fresh code first. */
export function useRefundAfterLeft() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, after, reason }: { id: string; after: "came_back" | "lost"; reason: string }) =>
      apiSend("POST", `/v1/orders/${encodeURIComponent(id)}/refund-after-left`, { after, reason }, cancelledSchema, LONG),
    onSettled: () => qc.invalidateQueries({ queryKey: orderKeys.all }),
  });
}

/** Where the piece labels print: six to an A4 sheet, or one piece to a 4 by 6 inch label with its order tag below. */
export type LabelSheet = "a4" | "4x6";

/** Downloads the order's piece labels (13c-5). A refusal (a product without its legal details) comes back as the
 * server's own sentence. */
export function usePieceLabels(orderId: string) {
  return useMutation({
    mutationFn: async (sheet: LabelSheet) => saveDownload(await apiDownload(`/v1/orders/${encodeURIComponent(orderId)}/piece-labels?sheet=${sheet}`)),
  });
}

/** Saves a gift's card (U7): the shopper's note under the NORAVÉ lockup, no prices, to print and put in the box. */
export function useGiftCard(orderId: string) {
  return useMutation({ mutationFn: async () => saveDownload(await apiDownload(`/v1/orders/${encodeURIComponent(orderId)}/gift-card`)) });
}

export type OrdersExportAsk = { from: string; to: string; withTest: boolean; format: DownloadFormat };

/** Saves the orders paid in the days for the CA (S9a-4e) as a spreadsheet, a PDF or Markdown. Asks for a fresh code first (the dialog opens by itself). */
export function useDownloadOrders() {
  return useMutation({
    mutationFn: async ({ from, to, withTest, format }: OrdersExportAsk) => {
      const q = new URLSearchParams({ from, to, format, ...(withTest ? { test: "1" } : {}) });
      return saveDownload(await apiDownload(`/v1/orders/export?${q}`));
    },
  });
}
