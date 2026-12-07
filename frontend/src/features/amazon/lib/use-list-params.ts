"use client";

import { usePathname, useSearchParams } from "next/navigation";
import { useCallback } from "react";

import { PAGE_SIZES, type PageSize } from "@/components/shared/pagination";

/** Page, size and any other list setting kept in the address, so a list survives reload and back. */
export function useListParams() {
  const pathname = usePathname();
  const params = useSearchParams();
  const n = Number(params.get("size"));
  const size: PageSize = (PAGE_SIZES as readonly number[]).includes(n) ? (n as PageSize) : 20;
  const page = Math.max(1, Math.floor(Number(params.get("page"))) || 1);
  const go = useCallback(
    (patch: Record<string, string>) => {
      const q = new URLSearchParams(window.location.search);
      for (const [k, v] of Object.entries(patch)) {
        if (v) q.set(k, v);
        else q.delete(k);
      }
      // The browser's own history, which Next follows: no trip to the server, so a lost connection keeps the page.
      window.history.replaceState(null, "", q.toString() ? `${pathname}?${q}` : pathname);
    },
    [pathname],
  );
  return { params, page, size, go };
}
