"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";

/**
 * Stops a person leaving a page with unsaved changes by accident. A reload or closing the tab
 * gets the browser's own warning. A click on a link inside the app and the Back button are caught
 * and `leaving` says where they were going, so the page can ask in the shared confirm dialog.
 * `stay` closes the question, `leave` goes on to where they were headed. With `samePage`, a link to another view of
 * the same page (the Site's parts, /site?part=menu) is not leaving, since the form stays on screen.
 */
export function useUnsavedGuard(dirty: boolean, samePage = false) {
  const router = useRouter();
  const [leaving, setLeaving] = useState<string | null>(null);
  const dirtyRef = useRef(dirty);
  const routerRef = useRef(router);
  useEffect(() => {
    dirtyRef.current = dirty;
    routerRef.current = router;
  });

  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  // Links inside the app: caught before the router follows them.
  useEffect(() => {
    if (!dirty) return;
    const onClick = (e: MouseEvent) => {
      if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
      const a = (e.target as Element | null)?.closest?.("a[href]");
      if (!(a instanceof HTMLAnchorElement) || a.target === "_blank" || a.hasAttribute("download")) return;
      const url = new URL(a.href, window.location.href);
      if (url.origin !== window.location.origin) return;
      // A jump inside this page (the section links) is not leaving.
      if (url.pathname === window.location.pathname && (samePage || url.search === window.location.search)) return;
      e.preventDefault();
      e.stopPropagation();
      setLeaving(url.pathname + url.search);
    };
    document.addEventListener("click", onClick, true);
    return () => document.removeEventListener("click", onClick, true);
  }, [dirty, samePage]);

  // The Back button: one extra history entry absorbs it, then the question is asked. There is
  // never more than one such entry. It is taken off again when the form is clean or the person leaves.
  const guardOn = useRef(false);
  const skipPops = useRef(0);
  const afterPop = useRef<string | null>(null);
  useEffect(() => {
    if (!dirty) return;
    window.history.pushState(null, "", window.location.href);
    const trap = window.location.href;
    guardOn.current = true;
    const hash = window.location.hash;
    const onPop = () => {
      // The pop we caused ourselves while taking the extra entry off.
      if (skipPops.current > 0) {
        skipPops.current -= 1;
        const to = afterPop.current;
        afterPop.current = null;
        if (to) routerRef.current.push(to);
        return;
      }
      // A jump to a section of this page changes only the hash. That is not Back.
      if (!dirtyRef.current || window.location.hash !== hash) return;
      window.history.pushState(null, "", window.location.href);
      setLeaving("back");
    };
    window.addEventListener("popstate", onPop);
    return () => {
      window.removeEventListener("popstate", onPop);
      if (guardOn.current) {
        guardOn.current = false;
        // A page that moved inside itself meanwhile (replace) made the extra entry a real one: going back would undo that move.
        if (window.location.href === trap) window.history.back();
      }
    };
  }, [dirty]);

  const stay = useCallback(() => setLeaving(null), []);
  const leave = useCallback(() => {
    const to = leaving;
    setLeaving(null);
    dirtyRef.current = false;
    if (to === "back") {
      guardOn.current = false;
      window.history.go(-2);
    } else if (to) {
      if (guardOn.current) {
        // Take the extra entry off first, so Back from the next page does not land here again.
        guardOn.current = false;
        skipPops.current += 1;
        afterPop.current = to;
        window.history.back();
      } else router.push(to);
    }
  }, [leaving, router]);

  return { leaving, stay, leave };
}
