"use client";

import { Eye, type LucideIcon } from "lucide-react";
import { useState } from "react";

import { Button } from "@/components/ui/button";

import { ApiError } from "@/lib/api/client";

import { previewMessage, usePreviewLink } from "../api/preview";

type Props = {
  /** Previewing needs the same permission as editing. */
  canEdit: boolean;
  dirty: boolean;
  /** True when a saved draft exists. With no draft and no unsaved changes there is nothing to show. */
  hasDraft?: boolean;
  /** Saves the draft and says whether it worked. Called only when there are unsaved changes. */
  ensureSaved: () => Promise<boolean>;
  /** A sentence for the bar when the preview could not open, or null to clear it. */
  onProblem: (message: string | null) => void;
  /** True while something else is running, such as a save. */
  disabled?: boolean;
  /** Shows the draft, or the published site when none waits, with this season look, whatever its dates say. "midnight" opens at Christmas and turns to the New Year a few seconds later. */
  look?: "christmas" | "new_year" | "midnight";
  /** Shows the women's side, or the published one when no draft waits, even while it is switched off. */
  women?: boolean;
  /** Opens in a window the size of a phone. */
  phone?: boolean;
  label?: string;
  icon?: LucideIcon;
};

const PHONE = "popup,width=390,height=844";

const BLOCKED = "Your browser blocked the new tab. Allow pop-ups for this site, then try again.";

/**
 * "Preview on the store": saves first when there are unsaved changes, asks for a preview link and opens it in a new
 * tab. The tab is opened on the click itself, before the waiting, because browsers only allow a pop-up straight
 * from a click. It is sent to the link when that is ready and closed when anything goes wrong.
 */
export function PreviewButton({ canEdit, dirty, hasDraft = true, ensureSaved, onProblem, disabled = false, look, women = false, phone = false, label = "Preview on the store", icon: Icon = Eye }: Props) {
  const link = usePreviewLink(Boolean(look) || women);
  const [busy, setBusy] = useState(false);

  const run = async () => {
    if (busy) return;
    if (!look && !women && !dirty && !hasDraft) {
      onProblem(previewMessage(new ApiError(409, "NOTHING_TO_PREVIEW", "")));
      return;
    }
    const tab = window.open("", "_blank", phone ? PHONE : undefined);
    if (tab) {
      try {
        tab.document.title = "Preview";
        tab.document.body.textContent = "Opening the preview";
      } catch {
        // A tab that cannot be written to is still sent to the link later.
      }
    }
    onProblem(null);
    setBusy(true);
    try {
      if (dirty && !(await ensureSaved())) {
        tab?.close();
        return;
      }
      const to = new URL((await link.mutateAsync()).url);
      if (look) to.searchParams.set("look", look);
      if (women) to.searchParams.set("for", "women");
      const url = to.href;
      if (tab && !tab.closed) {
        tab.opener = null;
        tab.location.href = url;
      } else {
        // With "noopener" the browser always answers null, which reads as blocked, so the opener is cut off here.
        const again = window.open(url, "_blank", phone ? PHONE : undefined);
        if (again) again.opener = null;
        else onProblem(BLOCKED);
      }
    } catch (e) {
      tab?.close();
      onProblem(previewMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={!canEdit || disabled} aria-disabled={busy || undefined} aria-busy={busy || undefined} onClick={() => void run()}>
      <Icon aria-hidden strokeWidth={1.5} />
      {label}
    </Button>
  );
}
