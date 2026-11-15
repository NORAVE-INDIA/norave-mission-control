"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useRef } from "react";

/**
 * Opens the Publish dialog once when the address has ?publish=1 (a link from the Publish screen or the store),
 * then takes the parameter off so a reload or Back does not open it again. When publishing is not possible the
 * dialog stays shut but the parameter still goes.
 */
export function usePublishParam(canOpen: boolean, open: () => void) {
  const params = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const handled = useRef(false);
  const wanted = params.get("publish") === "1";
  useEffect(() => {
    if (!wanted) {
      handled.current = false;
      return;
    }
    if (handled.current) return;
    handled.current = true;
    if (canOpen) open();
    const rest = new URLSearchParams(params.toString());
    rest.delete("publish");
    const query = rest.toString();
    router.replace(query ? `${pathname}?${query}` : pathname);
  }, [wanted, canOpen, open, params, router, pathname]);
}
