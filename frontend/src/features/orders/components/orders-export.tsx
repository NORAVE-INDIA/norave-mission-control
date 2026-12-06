"use client";

import { useId, useState } from "react";
import { Download } from "lucide-react";

import { DateField } from "@/components/shared/date-field";
import { FormModal } from "@/components/shared/form-modal";
import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { DOWNLOAD_FORMATS, type DownloadFormat } from "@/components/shared/download-menu";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { useSession } from "@/features/auth/components/session-provider";
import { todayIst } from "@/features/visits/lib/visits";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useDownloadOrders } from "../api/hooks";

const LABEL = "tracking-label text-[0.7rem] uppercase text-muted-foreground";

/** The first day of this month in IST, so the download starts on the month by default. */
export function monthStart(today: string): string {
  return `${today.slice(0, 8)}01`;
}

/**
 * Download orders for the CA (S9a-4e): the orders paid in chosen days as a spreadsheet, test orders left out unless
 * ticked. Owners, admins and finance only; the server asks for a fresh code and records the download. Everyone else
 * is told why in place of the button.
 */
export function OrdersExport() {
  const { can } = useSession();
  const id = useId();
  const [open, setOpen] = useState(false);
  const today = todayIst();
  const [from, setFrom] = useState(() => monthStart(today));
  const [to, setTo] = useState(today);
  const [withTest, setWithTest] = useState(false);
  const [format, setFormat] = useState<DownloadFormat>("csv");
  const download = useDownloadOrders();

  if (!can("orders.export")) {
    return <p className="max-w-56 text-xs text-muted-foreground sm:text-right">Only owners, admins and finance download orders.</p>;
  }
  const fields = download.error instanceof ApiError ? (download.error.fields ?? {}) : {};
  const error = download.error && !fields.from && !fields.to ? errorMessage(download.error) : null;
  return (
    <>
      <Button
        type="button" variant="outline" className="h-11 gap-2 px-4 sm:h-9"
        onClick={() => {
          // Fresh days each time, so a page left open overnight never ends the range yesterday.
          const now = todayIst();
          setFrom(monthStart(now));
          setTo(now);
          download.reset();
          setOpen(true);
        }}
      >
        <Download aria-hidden strokeWidth={1.5} className="size-4" />
        Download for the CA
      </Button>
      <FormModal
        open={open}
        onOpenChange={setOpen}
        title="Download orders"
        description="Every order paid in these days, with its invoice number, as a spreadsheet, a PDF or Markdown. You will be asked for a fresh code."
        submitLabel="Download"
        savingLabel="Preparing"
        pending={download.isPending}
        error={error}
        onSubmit={() => download.mutate({ from, to, withTest, format }, { onSuccess: () => setOpen(false) })}
      >
        <div className="grid grid-cols-2 gap-3">
          <div className="grid gap-1.5">
            <label htmlFor={`${id}-from`} className={LABEL}>From</label>
            <DateField id={`${id}-from`} label="From" value={from} max={to} disabled={download.isPending} invalid={!!fields.from} onChange={(v) => v && setFrom(v)} className="w-full" />
            {fields.from ? <p className="text-xs text-danger">{fields.from}</p> : null}
          </div>
          <div className="grid gap-1.5">
            <label htmlFor={`${id}-to`} className={LABEL}>To</label>
            <DateField id={`${id}-to`} label="To" value={to} min={from} max={today} disabled={download.isPending} invalid={!!fields.to} onChange={(v) => v && setTo(v)} className="w-full" />
            {fields.to ? <p className="text-xs text-danger">{fields.to}</p> : null}
          </div>
        </div>
        <ChoiceToggle
          label="As"
          options={DOWNLOAD_FORMATS.map((f) => ({ value: f.value, label: f.label, icon: f.icon }))}
          value={format}
          onChange={setFormat}
          disabled={download.isPending}
          className="grid-cols-1 sm:grid-cols-3"
        />
        <label htmlFor={`${id}-test`} className="flex min-h-11 items-center gap-3 text-sm text-foreground">
          <Checkbox id={`${id}-test`} checked={withTest} disabled={download.isPending} onCheckedChange={(v) => setWithTest(v === true)} />
          Include test orders
        </label>
      </FormModal>
    </>
  );
}
