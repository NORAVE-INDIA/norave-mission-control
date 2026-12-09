"use client";

import { useState } from "react";

import { CopyButton } from "@/components/shared/copy-button";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { PxSelect, type SelectOption } from "@/components/shared/px-select";
import { Input } from "@/components/ui/input";
import { env } from "@/lib/env";

import type { Campaign } from "../api/campaigns";

/** Where a link is shared, as the store's visit sources name it (analytics SourceLabel). */
const PLACES = {
  instagram: { label: "Instagram", source: "instagram", medium: "social" },
  whatsapp: { label: "WhatsApp", source: "whatsapp", medium: "chat" },
  email: { label: "An email sent by hand", source: "email", medium: "email" },
  other: { label: "Anywhere else", source: "link", medium: "link" },
} as const;
type Place = keyof typeof PLACES;
const PLACE_ITEMS: SelectOption[] = Object.entries(PLACES).map(([value, p]) => ({ value, label: p.label }));

const TYPED = "__typed";
const BAD_PATH = "Type a page of the store starting with /, like /collections/boots.";

/**
 * The store address for a page of this campaign, tagged so its visits and orders count on the campaign, with the
 * discount code when it works. Null when the typed path is not a page of the store.
 */
export function campaignLink(store: string, path: string, place: Place, code: string, discount: Campaign["discount"]): string | null {
  const base = new URL(store);
  if (!path.startsWith("/") || path.startsWith("//")) return null;
  let u: URL;
  try {
    u = new URL(path, base);
  } catch {
    return null;
  }
  if (u.origin !== base.origin) return null;
  const p = PLACES[place];
  u.searchParams.set("utm_source", p.source);
  u.searchParams.set("utm_medium", p.medium);
  u.searchParams.set("utm_campaign", code);
  if (discount?.works) u.searchParams.set("code", discount.code);
  return u.toString();
}

/** Campaign links (15h): a store page and where it is shared, then Copy. Links change nothing, so every role may make one. */
export function CampaignLinks({ campaign }: { campaign: Campaign }) {
  const [picked, setPage] = useState("/shop");
  const [typed, setTyped] = useState("");
  const [place, setPlace] = useState<Place>("instagram");
  const pages: SelectOption[] = [
    { value: "/shop", label: "The shop" },
    // A piece not on the store yet would open a page shoppers cannot see.
    ...campaign.pieces.filter((p) => p.status === "active").map((p) => ({ value: `/products/${p.slug}`, label: p.name })),
    { value: TYPED, label: "Another page" },
  ];
  // A piece taken off the campaign since it was picked falls back to the shop.
  const page = pages.some((p) => p.value === picked) ? picked : "/shop";
  const path = page === TYPED ? typed.trim() : page;
  const link = path ? campaignLink(env.NEXT_PUBLIC_STORE_URL, path, place, campaign.code, campaign.discount) : null;
  const pathError = page === TYPED && path && !link ? BAD_PATH : undefined;

  return (
    <div className="flex flex-col gap-4">
      <div className="grid gap-4 sm:grid-cols-2">
        <FormField id="campaign-link-page" label="Page">
          <PxSelect id="campaign-link-page" label="Page" value={page} onChange={setPage} items={pages} className="h-11 sm:h-9" />
        </FormField>
        <FormField id="campaign-link-place" label="Shared on">
          <PxSelect id="campaign-link-place" label="Shared on" value={place} onChange={(v) => setPlace(v as Place)} items={PLACE_ITEMS} className="h-11 sm:h-9" />
        </FormField>
      </div>
      {page === TYPED ? (
        <FormField id="campaign-link-path" label="Page address" error={pathError}>
          <Input {...fieldProps("campaign-link-path", pathError)} value={typed} onChange={(e) => setTyped(e.target.value)} placeholder="/collections/boots" maxLength={300} className="h-11 sm:h-9" />
        </FormField>
      ) : null}
      {link ? (
        <div className="flex flex-col gap-2 border border-border p-3 sm:flex-row sm:items-center">
          <p className="min-w-0 flex-1 break-all text-xs text-muted-foreground">{link}</p>
          <CopyButton value={link} label="Copy link" />
        </div>
      ) : null}
      <p className="text-xs text-muted-foreground">
        {campaign.discount?.works ? `The link puts ${campaign.discount.code} in the shopper's bag. ` : ""}
        Visits and orders from it count on this campaign as {campaign.code}.
      </p>
    </div>
  );
}
