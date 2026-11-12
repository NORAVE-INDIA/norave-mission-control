"use client";

import { ImagePlus, PenLine } from "lucide-react";
import { useId, useState } from "react";

import { MediaPicker } from "@/components/shared/media-picker";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { useMediaAsset } from "@/features/media/api/hooks";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { signatureSrc, useAddSignature, useSaveSeller, type Seller, type SellerInput, type SellerProfile } from "../api/seller";
import { SignaturePad } from "./signature-pad";

const BUTTON = "h-11 px-4 sm:h-9";

function toInput(p: SellerProfile | null): SellerInput {
  return {
    legal_name: p?.legal_name ?? "",
    trade_name: p?.trade_name ?? "NORAVE",
    gstin: p?.gstin ?? "",
    address_line1: p?.address_line1 ?? "",
    address_line2: p?.address_line2 ?? "",
    city: p?.city ?? "",
    pincode: p?.pincode ?? "",
    email: p?.email ?? "",
    phone: p?.phone ?? "",
    logo_asset_id: p?.logo_asset_id ?? null,
    signature_id: p?.signature?.id ?? null,
    signatory_name: p?.signatory_name ?? "",
    signatory_title: p?.signatory_title ?? "Authorised signatory",
    series_prefix: p?.series_prefix ?? "NRV",
    terms: p?.terms ?? "",
    footer: p?.footer ?? "",
  };
}

type FieldProps = {
  id: string;
  label: string;
  value: string;
  onChange: (v: string) => void;
  error?: string;
  hint?: string;
  max: number;
  inputMode?: "text" | "numeric" | "email" | "tel";
  upper?: boolean;
  className?: string;
};

/** One labelled text box with its hint or error underneath. */
function Field({ id, label, value, onChange, error, hint, max, inputMode, upper, className }: FieldProps) {
  return (
    <div className={cn("grid min-w-0 gap-1.5", className)}>
      <Label htmlFor={id}>{label}</Label>
      <Input id={id} value={value} maxLength={max} inputMode={inputMode} aria-invalid={!!error} aria-describedby={`${id}-note`} onChange={(e) => onChange(upper ? e.target.value.toUpperCase() : e.target.value)} className="h-11 sm:h-9" />
      <p id={`${id}-note`} className={cn("text-xs", error ? "text-danger" : "text-muted-foreground")}>
        {error || hint || " "}
      </p>
    </div>
  );
}

function Section({ title, text, children }: { title: string; text?: string; children: React.ReactNode }) {
  return (
    <section className="grid gap-4 border border-border p-4 sm:p-5">
      <div className="flex flex-col gap-1">
        <h2 className="font-display text-lg text-foreground">{title}</h2>
        {text ? <p className="text-xs text-muted-foreground">{text}</p> : null}
      </div>
      {children}
    </section>
  );
}

/** The logo chosen from the media library, shown small with Change and Remove. */
function LogoChoice({ assetId, savedUrl, disabled, onPick, onRemove }: { assetId: string | null; savedUrl: string | null; disabled: boolean; onPick: () => void; onRemove: () => void }) {
  const asset = useMediaAsset(assetId);
  const src = asset.data?.thumb_url ?? savedUrl;
  return (
    <div className="flex flex-wrap items-center gap-3">
      <div className="flex h-16 w-32 items-center justify-center border border-border bg-surface">
        {assetId && src ? (
          // Served from the media bucket, already resized.
          // eslint-disable-next-line @next/next/no-img-element
          <img src={src} alt="Invoice logo" className="max-h-14 max-w-28 object-contain" />
        ) : (
          <span className="text-xs text-muted-foreground">No logo</span>
        )}
      </div>
      <Button type="button" variant="outline" className={cn(BUTTON, "gap-2")} disabled={disabled} onClick={onPick}>
        <ImagePlus aria-hidden strokeWidth={1.5} className="size-4" />
        {assetId ? "Change logo" : "Choose logo"}
      </Button>
      {assetId ? (
        <Button type="button" variant="ghost" className={BUTTON} disabled={disabled} onClick={onRemove}>
          Remove
        </Button>
      ) : null}
    </div>
  );
}

type Props = { seller: Seller; canManage: boolean; onSaved: (message: string) => void };

/**
 * The seller details form. Saving makes a new version (asked to confirm with a
 * 2FA code), so invoices already issued keep the details they were made with.
 */
export function SellerForm({ seller, canManage, onSaved }: Props) {
  const id = useId();
  const profile = seller.profile;
  const [v, setV] = useState<SellerInput>(() => toInput(profile));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [picking, setPicking] = useState(false);
  const [signing, setSigning] = useState(false);
  const save = useSaveSeller();
  const addSignature = useAddSignature();
  // Typing in a field clears its message, so a fixed mistake stops showing as one.
  const set = (k: keyof SellerInput) => (value: string) => {
    setV((old) => ({ ...old, [k]: value }));
    setErrors((old) => (old[k] ? { ...old, [k]: "" } : old));
  };
  const busy = save.isPending;
  const locked = !canManage || busy;

  const gstState = seller.states.find((s) => s.code === v.gstin.slice(0, 2));
  const prefix = v.series_prefix.trim().toUpperCase();
  const preview = prefix === (profile?.series_prefix ?? "NRV") ? seller.next_number : `${prefix || "NRV"}/${seller.fy}/00001`;

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    setErrors({});
    save
      .mutateAsync(v)
      .then((s) => onSaved(s.profile && s.profile.version !== profile?.version ? `Saved as version ${s.profile.version}. Invoices issued before keep their old details.` : "Nothing changed."))
      .catch((err: unknown) => setErrors(err instanceof ApiError && err.fields ? err.fields : { form: `That did not save. ${errorMessage(err)}` }));
  };

  const onSigned = (file: Blob, method: "drawn" | "typed" | "uploaded") => {
    addSignature.mutate(
      { file, method },
      {
        onSuccess: (sig) => {
          setV((old) => ({ ...old, signature_id: sig.id }));
          setSigning(false);
          onSaved("Signature ready. Save to use it on invoices.");
        },
        onError: (err) => setErrors({ signature_id: err instanceof ApiError && err.fields?.file ? err.fields.file : `The signature was not kept. ${errorMessage(err)}` }),
      },
    );
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-5">
      <fieldset disabled={locked} className="m-0 grid min-w-0 gap-5 border-0 p-0">
        <Section title="Business" text="As on the GST registration certificate.">
          <div className="grid gap-x-4 md:grid-cols-2">
            <Field id={`${id}-legal`} label="Legal name" value={v.legal_name} onChange={set("legal_name")} error={errors.legal_name} max={120} />
            <Field id={`${id}-trade`} label="Trade name" value={v.trade_name} onChange={set("trade_name")} error={errors.trade_name} max={120} />
            <Field
              id={`${id}-gstin`}
              label="GSTIN"
              value={v.gstin}
              onChange={set("gstin")}
              error={errors.gstin}
              max={15}
              upper
              hint={v.gstin.length >= 12 ? `PAN ${v.gstin.slice(2, 12)}${gstState ? `, state ${gstState.code} ${gstState.name}` : ""}` : "15 characters, checked when you save."}
            />
          </div>
        </Section>

        <Section title="Address" text="Printed under the name on every invoice. The state comes from the GSTIN.">
          <div className="grid gap-x-4 md:grid-cols-2">
            <Field id={`${id}-a1`} label="Address line 1" value={v.address_line1} onChange={set("address_line1")} error={errors.address_line1} max={120} />
            <Field id={`${id}-a2`} label="Address line 2" value={v.address_line2} onChange={set("address_line2")} error={errors.address_line2} max={120} hint="Optional." />
            <Field id={`${id}-city`} label="Town or city" value={v.city} onChange={set("city")} error={errors.city} max={60} />
            <Field id={`${id}-pin`} label="PIN code" value={v.pincode} onChange={set("pincode")} error={errors.pincode} max={6} inputMode="numeric" hint={gstState ? `State: ${gstState.name}` : undefined} />
            <Field id={`${id}-email`} label="Email on invoices" value={v.email} onChange={set("email")} error={errors.email} max={254} inputMode="email" hint="Optional." />
            <Field id={`${id}-phone`} label="Phone on invoices" value={v.phone} onChange={set("phone")} error={errors.phone} max={16} inputMode="tel" hint="Optional, 10 digits." />
          </div>
        </Section>

        <Section title="Logo and signature" text="The signature sits over the signatory's name at the foot of the invoice.">
          <div className="grid gap-2">
            <span className="text-sm font-medium text-foreground">Logo</span>
            <LogoChoice assetId={v.logo_asset_id} savedUrl={profile?.logo_url ?? null} disabled={locked} onPick={() => setPicking(true)} onRemove={() => setV((old) => ({ ...old, logo_asset_id: null }))} />
            {errors.logo_asset_id ? <p className="text-xs text-danger">{errors.logo_asset_id}</p> : null}
          </div>
          <div className="grid gap-2">
            <span className="text-sm font-medium text-foreground">Signature</span>
            <div className="flex flex-wrap items-center gap-3">
              <div className="flex h-20 w-56 items-center justify-center border border-border bg-surface px-2">
                {v.signature_id ? (
                  // Served by Mission Control behind login. Shown on a light card so black ink reads in both themes.
                  // eslint-disable-next-line @next/next/no-img-element
                  <img src={signatureSrc(v.signature_id)} alt="Signature on invoices" className="max-h-16 max-w-52 object-contain dark:invert" />
                ) : (
                  <span className="text-xs text-muted-foreground">No signature yet</span>
                )}
              </div>
              <Button type="button" variant="outline" className={cn(BUTTON, "gap-2")} disabled={locked} onClick={() => setSigning(true)}>
                <PenLine aria-hidden strokeWidth={1.5} className="size-4" />
                {v.signature_id ? "Sign again" : "Add signature"}
              </Button>
              {v.signature_id ? (
                <Button type="button" variant="ghost" className={BUTTON} disabled={locked} onClick={() => setV((old) => ({ ...old, signature_id: null }))}>
                  Remove
                </Button>
              ) : null}
            </div>
            {errors.signature_id ? <p className="text-xs text-danger">{errors.signature_id}</p> : null}
          </div>
          <div className="grid gap-x-4 md:grid-cols-2">
            <Field id={`${id}-sname`} label="Signed by" value={v.signatory_name} onChange={set("signatory_name")} error={errors.signatory_name} max={80} />
            <Field id={`${id}-stitle`} label="Their title" value={v.signatory_title} onChange={set("signatory_title")} error={errors.signatory_title} max={60} />
          </div>
        </Section>

        <Section title="Invoice numbers" text="One series per financial year, April to March. Numbers are given only when an invoice is issued, so there are no gaps.">
          <div className="grid items-start gap-x-4 md:grid-cols-2">
            <Field id={`${id}-prefix`} label="Series letters" value={v.series_prefix} onChange={set("series_prefix")} error={errors.series_prefix} max={4} upper hint="2 to 4 capital letters." />
            <div className="grid gap-1.5">
              <span className="text-sm font-medium text-foreground">Next invoice</span>
              <p className="flex h-11 items-center border border-border bg-surface px-3 font-mono text-sm tabular-nums text-foreground sm:h-9">{preview}</p>
            </div>
          </div>
        </Section>

        <Section title="Words on the invoice">
          <div className="grid gap-1.5">
            <Label htmlFor={`${id}-terms`}>Terms</Label>
            <Textarea id={`${id}-terms`} value={v.terms} maxLength={600} rows={4} onChange={(e) => set("terms")(e.target.value)} aria-invalid={!!errors.terms} />
            <p className={cn("text-xs", errors.terms ? "text-danger" : "text-muted-foreground")}>{errors.terms ?? `${v.terms.length} of 600. For example returns and exchange terms.`}</p>
          </div>
          <Field id={`${id}-footer`} label="Footer line" value={v.footer} onChange={set("footer")} error={errors.footer} max={200} hint="Optional, one line, for example a thank you." />
        </Section>
      </fieldset>

      {errors.form ? (
        <p role="alert" className="text-sm text-danger">
          {errors.form}
        </p>
      ) : null}
      {canManage ? (
        <div className="sticky bottom-0 -mx-4 flex justify-end border-t border-border bg-background/95 px-4 py-3 backdrop-blur-md sm:-mx-6 sm:px-6 lg:-mx-8 lg:px-8">
          <Button type="submit" className={cn(BUTTON, "w-full sm:w-auto")} disabled={busy}>
            {busy ? "Saving" : "Save new version"}
          </Button>
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">Only the owner can change these details.</p>
      )}

      <MediaPicker open={picking} onOpenChange={setPicking} title="Logo for invoices" onPick={(ids) => setV((old) => ({ ...old, logo_asset_id: ids[0] ?? old.logo_asset_id }))} />
      <Dialog open={signing} onOpenChange={(open) => (addSignature.isPending ? null : setSigning(open))}>
        <DialogContent className="w-[min(40rem,calc(100vw-2rem))] max-w-none gap-4 sm:max-w-xl">
          <DialogTitle className="font-display text-lg">Signature for invoices</DialogTitle>
          <DialogDescription>Draw it, type the name, or upload a see-through picture.</DialogDescription>
          {signing ? <SignaturePad name={v.signatory_name} busy={addSignature.isPending} onDone={onSigned} onCancel={() => setSigning(false)} /> : null}
        </DialogContent>
      </Dialog>
    </form>
  );
}
