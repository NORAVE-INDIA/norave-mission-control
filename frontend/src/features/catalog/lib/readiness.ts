import type { ReadinessItem } from "../api/schemas";

/**
 * The editor sections in page order. The one list the section bar, the scroll links and the readiness links all use.
 * A section with a permission is shown only to people who have it.
 */
export const SECTIONS: readonly { id: SectionId; label: string; permission?: "costs.view" }[] = [
  { id: "basics", label: "Basics" },
  { id: "images", label: "Images" },
  { id: "lookbook", label: "Lookbook" },
  { id: "variants", label: "Variants" },
  { id: "prices", label: "Prices" },
  { id: "costs", label: "Purchase cost", permission: "costs.view" },
  { id: "stock", label: "Stock" },
  { id: "batches", label: "Batches" },
  { id: "seo", label: "SEO" },
  { id: "story", label: "Details and questions" },
  { id: "fit", label: "Size and fit" },
  { id: "legal", label: "Tax and legal" },
  { id: "amazon", label: "Amazon" },
];

export type SectionId = "basics" | "images" | "lookbook" | "variants" | "prices" | "costs" | "stock" | "batches" | "seo" | "story" | "fit" | "legal" | "amazon";

/** The sections a person sees: those without a permission, and those whose permission they have. */
export function sectionsFor(can: (p: "costs.view") => boolean) {
  return SECTIONS.filter((s) => !s.permission || can(s.permission));
}

/** Where each readiness code is fixed. The server also sends a section, which is used for any code not listed here. */
const CODE_SECTION: Record<string, SectionId> = {
  NO_IMAGE: "images",
  LOOKBOOK_TOO_FEW: "lookbook",
  NO_VARIANT: "variants",
  NO_BARCODE: "variants",
  NO_PRICE: "prices",
  NO_STOCK: "stock",
  NO_SEO_DESCRIPTION: "seo",
  NO_DETAILS: "story",
  NO_SIZE_CHART: "fit",
  NO_DESCRIPTION: "basics",
  NO_HSN: "legal",
  NO_GST_RATE: "legal",
  GST_BAND_EDGE: "legal",
  NO_LEGAL_MAKER: "legal",
  NO_LEGAL_QUANTITY: "legal",
  NO_LEGAL_DATE: "legal",
  NO_CARE_CONTACT: "legal",
};

const IDS = new Set<string>(SECTIONS.map((s) => s.id));

/** The section a readiness item links to. Unknown means Basics. */
export function sectionFor(item: Pick<ReadinessItem, "code" | "section">): SectionId {
  return CODE_SECTION[item.code] ?? (IDS.has(item.section) ? (item.section as SectionId) : "basics");
}

/** The page address piece that scrolls to a section. */
export function sectionAnchor(id: SectionId): string {
  return `section-${id}`;
}

/** Items still needed to publish, then the quiet warnings. */
export function splitReadiness(items: readonly ReadinessItem[]): { required: ReadinessItem[]; warnings: ReadinessItem[] } {
  return { required: items.filter((i) => i.level === "required"), warnings: items.filter((i) => i.level === "warning") };
}
