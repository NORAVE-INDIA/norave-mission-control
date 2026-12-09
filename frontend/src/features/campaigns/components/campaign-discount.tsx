"use client";

import { FormField } from "@/components/shared/form-field";
import { PxSelect, type SelectOption } from "@/components/shared/px-select";
import { Skeleton } from "@/components/ui/skeleton";
import { useDiscountCodes } from "@/features/catalog/api/discounts";
import { codeGives } from "@/features/catalog/lib/discount";

import type { CampaignDiscount } from "../api/campaigns";

const HINT = "Its emails' buttons and its links carry the code, so a tap puts it in the shopper's bag. Codes are made in Discounts.";

/** Why the saved code is not carried now, or null when it is. */
function notCarried(d: CampaignDiscount | null): string | null {
  if (!d || d.works) return null;
  if (d.state === "off") return `${d.code} is switched off in Discounts, so emails and links go without it.`;
  if (d.state === "ended") return `${d.code} has ended, so emails and links go without it.`;
  return `${d.code} has not started yet, so emails and links go without it until it does.`;
}

/**
 * The campaign's discount (15h): one code everyone can use, picked from Discounts. Codes switched off, ended or made
 * as a batch of one-off codes are not offered; the saved one stays in the list even when it no longer works, with why.
 */
export function CampaignDiscountField({
  value,
  saved,
  disabled,
  error,
  onChange,
}: {
  value: string;
  saved: CampaignDiscount | null;
  disabled: boolean;
  error?: string;
  onChange: (id: string) => void;
}) {
  const codes = useDiscountCodes();
  // The time the codes were read (they are read again when the tab comes back), so "ended" matches the list.
  const now = codes.dataUpdatedAt;
  const items: SelectOption[] = [{ value: "", label: "No discount" }];
  for (const c of codes.data?.items ?? []) {
    const usable = c.active && !c.batch_size && !c.for_person && (!c.ends_at || Date.parse(c.ends_at) > now);
    if (usable || c.id === saved?.id) items.push({ value: c.id, label: c.code, description: codeGives(c) });
  }
  if (saved && !items.some((i) => i.value === saved.id)) items.push({ value: saved.id, label: saved.code });
  const why = value === saved?.id ? notCarried(saved) : null;
  return (
    <FormField id="campaign-discount" label="Discount" error={error} hint={why ?? HINT}>
      {codes.isPending ? (
        <Skeleton className="h-11 w-[58%] sm:h-9" />
      ) : (
        <PxSelect id="campaign-discount" label="Discount" value={value} onChange={onChange} items={items} disabled={disabled} invalid={Boolean(error)} describedBy="campaign-discount-hint" className="h-11 sm:h-9" />
      )}
    </FormField>
  );
}
