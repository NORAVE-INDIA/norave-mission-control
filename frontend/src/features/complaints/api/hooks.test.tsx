import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";

import { useTicketAction } from "./hooks";

const apiSend = vi.hoisted(() => vi.fn());
vi.mock("@/lib/api/client", async (real) => ({ ...(await real<object>()), apiSend }));

it("sends a reply once on a double tap, and again on a later one", async () => {
  apiSend.mockResolvedValue({ done: true });
  const client = new QueryClient();
  const { result } = renderHook(() => useTicketAction("reply"), { wrapper: ({ children }) => <QueryClientProvider client={client}>{children}</QueryClientProvider> });
  act(() => {
    result.current.mutate({ id: "t1", text: "Yes, in black." });
    result.current.mutate({ id: "t1", text: "Yes, in black." });
  });
  await waitFor(() => expect(result.current.isSuccess).toBe(true));
  expect(apiSend).toHaveBeenCalledTimes(1);
  act(() => result.current.mutate({ id: "t1", text: "And in brown." }));
  await waitFor(() => expect(apiSend).toHaveBeenCalledTimes(2));
});
