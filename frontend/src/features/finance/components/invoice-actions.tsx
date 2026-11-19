"use client";

import { useQueryClient } from "@tanstack/react-query";
import { Download, ExternalLink, Mail } from "lucide-react";
import Link from "next/link";
import { useEffect, useId, useRef, useState } from "react";

import { FormModal } from "@/components/shared/form-modal";
import { Button, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useSession } from "@/features/auth/components/session-provider";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { invoiceKeys, invoicePdfUrl, useEmailInvoice, type Invoice } from "../api/invoices";
import { BUTTON } from "@/components/shared/form-bits";

const PRESS = "transition-transform duration-150 ease-out active:scale-[0.97]";

function EmailDialog({ invoice, open, onOpenChange, onDone }: { invoice: Invoice; open: boolean; onOpenChange: (o: boolean) => void; onDone: (msg: string) => void }) {
  const id = useId();
  const send = useEmailInvoice(invoice.id);
  const [to, setTo] = useState(invoice.buyer_email);
  const fieldError = send.error instanceof ApiError ? send.error.fields?.to : undefined;
  return (
    <FormModal
      open={open}
      onOpenChange={(o) => {
        if (!o) send.reset();
        onOpenChange(o);
      }}
      title={`Email ${invoice.number}`}
      description="The original PDF goes to this address, the same file every time. Replies go to the invoice email in the seller details."
      submitLabel="Send invoice"
      savingLabel="Sending"
      pending={send.isPending}
      submitDisabled={to.trim() === ""}
      error={send.error && !fieldError ? errorMessage(send.error) : null}
      onSubmit={() =>
        send.mutateAsync(to).then(
          () => {
            onOpenChange(false);
            onDone(`${invoice.number} was emailed.`);
          },
          () => undefined,
        )
      }
    >
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-to`}>Customer&apos;s email</Label>
        <Input
          id={`${id}-to`}
          type="email"
          inputMode="email"
          autoComplete="off"
          value={to}
          maxLength={254}
          disabled={send.isPending}
          aria-invalid={!!fieldError}
          aria-describedby={`${id}-note`}
          onChange={(e) => {
            setTo(e.target.value);
            if (send.error) send.reset();
          }}
          className="h-11 sm:h-9"
        />
        <p id={`${id}-note`} className={cn("text-xs", fieldError ? "text-danger" : "text-muted-foreground")}>
          {fieldError || "The history keeps this address partly hidden."}
        </p>
      </div>
    </FormModal>
  );
}

/**
 * What can be done with an issued invoice: download or open its PDF and email it to the customer. Opening and
 * downloading are written in the history, so it is fetched again shortly after.
 */
export function InvoiceActions({ invoice, onNotice }: { invoice: Invoice; onNotice: (msg: string) => void }) {
  const { can } = useSession();
  const qc = useQueryClient();
  const [emailing, setEmailing] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    [],
  );
  const refreshSoon = () => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => void qc.invalidateQueries({ queryKey: invoiceKeys.detail(invoice.id) }), 1500);
  };
  const issued = invoice.status === "issued";
  const mayEmail = issued && can("invoices.issue");
  return (
    <div className="mb-4 grid gap-2">
      <div className="grid grid-cols-2 gap-2 sm:flex sm:flex-wrap">
        <a href={invoicePdfUrl(invoice.id)} onClick={refreshSoon} className={cn(buttonVariants(), BUTTON, PRESS, "gap-2")}>
          <Download aria-hidden strokeWidth={1.5} className="size-4" />
          Download PDF
        </a>
        <a href={invoicePdfUrl(invoice.id, true)} target="_blank" rel="noopener" onClick={refreshSoon} className={cn(buttonVariants({ variant: "outline" }), BUTTON, PRESS, "gap-2")}>
          <ExternalLink aria-hidden strokeWidth={1.5} className="size-4" />
          Open PDF
        </a>
        {mayEmail && invoice.email_ready ? (
          <Button variant="outline" className={cn(BUTTON, PRESS, "col-span-2 gap-2 sm:col-span-1")} onClick={() => setEmailing(true)}>
            <Mail aria-hidden strokeWidth={1.5} className="size-4" />
            Email to customer
          </Button>
        ) : null}
      </div>
      {mayEmail && !invoice.email_ready ? (
        <p className="text-sm text-pretty text-muted-foreground">
          Email is not set up yet. Download the PDF and send it on WhatsApp
          {can("integrations.view") ? (
            <>
              , or add the Resend key in{" "}
              <Link href="/integrations" className="text-foreground underline underline-offset-4">
                Integrations
              </Link>
              .
            </>
          ) : (
            "."
          )}
        </p>
      ) : null}
      {emailing ? <EmailDialog invoice={invoice} open={emailing} onOpenChange={setEmailing} onDone={onNotice} /> : null}
    </div>
  );
}
