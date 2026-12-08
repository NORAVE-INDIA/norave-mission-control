"use client";

import { CalendarDays } from "lucide-react";
import { useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { CopyButton } from "@/components/shared/copy-button";
import { Section } from "@/components/shared/form-bits";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";

import { useCalendarLink, useMakeCalendarLink, useRemoveCalendarLink } from "../api/calendar";

type Asking = "" | "new" | "off";

/**
 * The member's own Google Calendar link (15e). Made here, shown only once (it is never kept, only its fingerprint),
 * read by Google with no sign in. A new link stops the old one at once; turning it off stops it for good. It follows
 * the member: when they leave campaigns or are disabled, it stops on its own.
 */
export function CalendarLinkCard() {
  const link = useCalendarLink();
  const make = useMakeCalendarLink();
  const remove = useRemoveCalendarLink();
  const [url, setUrl] = useState("");
  const [asking, setAsking] = useState<Asking>("");
  const busy = make.isPending || remove.isPending;

  const makeNow = () =>
    make.mutate(undefined, {
      onSuccess: (made) => {
        setUrl(made.url ?? "");
        setAsking("");
      },
    });

  return (
    <Section title="Google Calendar" icon={CalendarDays} text="Every campaign's days and emails in your own Google Calendar. The link is yours alone, so keep it private.">
      {link.isPending ? (
        <div aria-busy aria-label="Loading" className="grid gap-2">
          <Skeleton className="h-4 w-3/5" />
          <Skeleton className="h-9 w-48" />
        </div>
      ) : link.error ? (
        <p role="alert" className="text-sm text-danger">
          {errorMessage(link.error)}
        </p>
      ) : (
        <div className="grid gap-4">
          {url ? (
            <div className="grid gap-3">
              <label htmlFor="calendar-link" className="text-sm leading-none font-medium">
                Your calendar link
              </label>
              <div className="flex flex-col gap-2 sm:flex-row">
                <Input id="calendar-link" readOnly value={url} className="h-11 font-mono text-xs sm:h-9" onFocus={(e) => e.currentTarget.select()} />
                <CopyButton value={url} />
              </div>
              <p className="text-xs text-muted-foreground">This is the only time it is shown. Copy it now; if it is lost, make a new one.</p>
              <ol className="grid list-decimal gap-1 pl-5 text-sm text-muted-foreground">
                <li>Open Google Calendar on a computer.</li>
                <li>Next to Other calendars, choose the plus, then From URL.</li>
                <li>Paste the link and choose Add calendar.</li>
              </ol>
              <p className="text-xs text-muted-foreground">Google brings in changes on its own, sometimes only a few times a day.</p>
            </div>
          ) : link.data?.on ? (
            <p className="text-sm text-muted-foreground">
              Your link is on, made {formatStamp(link.data.made_at)}.{" "}
              {link.data.read_at ? `A calendar last read it ${formatStamp(link.data.read_at)}.` : "No calendar has read it yet."}
            </p>
          ) : (
            <p className="text-sm text-muted-foreground">You have no calendar link yet.</p>
          )}
          {make.error && !asking ? (
            <p role="alert" className="text-sm text-danger">
              {errorMessage(make.error)}
            </p>
          ) : null}
          <div className="flex flex-wrap gap-2">
            {link.data?.on ? (
              <>
                <Button type="button" variant="outline" className="h-11 sm:h-9" disabled={busy} onClick={() => setAsking("new")}>
                  Make a new link
                </Button>
                <Button type="button" variant="outline" className="h-11 sm:h-9" disabled={busy} onClick={() => setAsking("off")}>
                  Turn off
                </Button>
              </>
            ) : (
              <Button type="button" className="h-11 sm:h-9" disabled={busy} onClick={makeNow}>
                {make.isPending ? "Making" : "Make my calendar link"}
              </Button>
            )}
          </div>
        </div>
      )}
      <ConfirmDialog
        open={asking === "new"}
        onOpenChange={(o) => {
          if (busy) return;
          if (!o) make.reset();
          setAsking(o ? "new" : "");
        }}
        title="Make a new calendar link?"
        description="The old link stops at once. A calendar that uses it gets no more campaigns until you add the new one."
        confirmLabel="Make a new link"
        pendingLabel="Making"
        pending={make.isPending}
        error={make.error ? errorMessage(make.error) : null}
        onConfirm={makeNow}
      />
      <ConfirmDialog
        open={asking === "off"}
        onOpenChange={(o) => {
          if (busy) return;
          if (!o) remove.reset();
          setAsking(o ? "off" : "");
        }}
        title="Turn your calendar link off?"
        description="It stops at once, and your calendar gets no more campaigns. You can make a new link later."
        confirmLabel="Turn off"
        pendingLabel="Turning off"
        destructive
        pending={remove.isPending}
        error={remove.error ? errorMessage(remove.error) : null}
        onConfirm={() =>
          remove.mutate(undefined, {
            onSuccess: () => {
              setUrl("");
              setAsking("");
            },
          })
        }
      />
    </Section>
  );
}
