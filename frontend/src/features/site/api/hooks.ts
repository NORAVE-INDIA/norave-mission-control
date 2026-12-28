"use client";

import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { PUBLISH_TIMEOUT_MS } from "@/features/publish/api/hooks";
import { publishKeys } from "@/features/publish/api/keys";
import { apiGet, apiSend } from "@/lib/api/client";

import { siteKeys } from "./keys";
import { linkTargetsSchema, type Notify, siteSchema, type Site, type Women } from "./schemas";

export function useSite() {
  return useQuery({
    queryKey: siteKeys.doc(),
    queryFn: ({ signal }) => apiGet("/v1/site", siteSchema, signal),
    // The person's unsaved text lives in the form, so a background reload never needs to run.
    refetchOnWindowFocus: false,
  });
}

/** The store pages a link can lead to right now, for the link picker. Read when a picker opens. */
export function useLinkTargets(enabled: boolean) {
  return useQuery({
    queryKey: siteKeys.links(),
    queryFn: ({ signal }) => apiGet("/v1/site/links", linkTargetsSchema, signal),
    enabled,
    staleTime: 30_000,
  });
}

/** Fetches the site again, now. Used by "Reload" when someone else changed the draft. */
export function reloadSite(qc: QueryClient) {
  return qc.fetchQuery({ queryKey: siteKeys.doc(), queryFn: ({ signal }) => apiGet("/v1/site", siteSchema, signal), staleTime: 0 });
}

/** The pages document a save sends. Photographs send only the asset, the description and the focus point. */
export type PagesBody = { home: { sections: SectionBody[] }; women: { sections: SectionBody[] }; list: { id: string; slug: string; title: string; hidden: boolean; seo: { title: string; description: string }; sections: SectionBody[]; story?: { on: boolean; date: string; excerpt: string; cover: SectionBody; side?: "men" | "women" } }[] };
export type SectionBody = { id: string; type: string; hidden: boolean; eyebrow?: string; headline?: string; heading?: string; body?: string; cta?: { label: string; href: string } | null; hat?: boolean; product_slug?: string; asset_id?: string; alt?: string; focus?: { x: number; y: number }; caption?: string; align?: string; layout?: string; count?: number; view_all?: string; button_label?: string; offers?: boolean; offers_label?: string; updated?: string };

/** What the draft save sends: the revision it started from and the home fields. Hero sends only the asset and the focus point. */
export type DraftBody = {
  revision: number | null;
  home?: {
    eyebrow: string;
    headline: string;
    body: string;
    cta: { label: string; href: string } | null;
    hero: { asset_id: string; focus: { x: number; y: number } } | null;
  };
  footer?: {
    note: string;
    social: { network: string; href: string }[];
    columns: { title: string; links: { label: string; href: string; on: boolean }[] }[];
  };
  announcement?: { text: string; href: string; on: boolean };
  notice?: { text: string; allow: string; day: string };
  notify?: Notify;
  checkout?: Record<"lede" | "note1_title" | "note1_line" | "note2_title" | "note2_line" | "note3_title" | "note3_line" | "pay_line" | "gift_line" | "closing", string>;
  nav?: { label: string; href: string; on: boolean }[];
  brand?: { name: string; tagline: string };
  fonts?: { heading: string; body: string };
  theme?: { greys: string };
  emails?: Record<string, { subject: string; body: string }>;
  seo?: { title: string; title_template: string; description: string };
  mode?: { state: string; title: string; body: string };
  redirects?: { from: string; to: string }[];
  women?: Women;
  pages?: PagesBody;
  contact?: { email: string; phone: string; hours: string; questions: { question: string; answer: string }[] };
};

export function useSaveDraft() {
  const qc = useQueryClient();
  return useMutation({
    // As long as publishing waits: giving up while the server still saves says "failed" about a save that worked.
    mutationFn: (body: DraftBody) => apiSend("PUT", "/v1/site/draft", body, siteSchema, { timeoutMs: PUBLISH_TIMEOUT_MS }),
    onSuccess: (site: Site) => {
      qc.setQueryData(siteKeys.doc(), site);
      return qc.invalidateQueries({ queryKey: publishKeys.all({ kind: "site" }) });
    },
  });
}
