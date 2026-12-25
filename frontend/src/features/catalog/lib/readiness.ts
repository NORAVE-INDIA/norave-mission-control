import type { ReadinessItem } from "../api/schemas";

/** The headings the sections sit under (E2c), in page order. Looks sit with what shoppers read, as they show on its store page. */
export const GROUPS = [
  { id: "essentials", label: "Essentials" },
  { id: "stock", label: "Stock and batches" },
  { id: "shopper", label: "Shopper details" },
  { id: "legal", label: "Tax and legal" },
  { id: "amazon", label: "Amazon" },
] as const;
export type GroupId = (typeof GROUPS)[number]["id"];

/**
 * The editor sections in page order, each under its heading. The one list the section menu, the scroll links and the
 * readiness links all use. A section with a permission is shown only to people who have it.
 */
export const SECTIONS: readonly { id: SectionId; label: string; group: GroupId; permission?: "costs.view" }[] = [
  { id: "basics", label: "Basics", group: "essentials" },
  { id: "images", label: "Images", group: "essentials" },
  { id: "variants", label: "Variants", group: "essentials" },
  { id: "prices", label: "Prices", group: "essentials" },
  { id: "costs", label: "Purchase cost", group: "essentials", permission: "costs.view" },
  { id: "stock", label: "Stock", group: "stock" },
  { id: "batches", label: "Batches", group: "stock" },
  { id: "lookbook", label: "Lookbook", group: "shopper" },
  { id: "story", label: "Details and questions", group: "shopper" },
  { id: "fit", label: "Size and fit", group: "shopper" },
  { id: "pairs", label: "Wear it with", group: "shopper" },
  { id: "seo", label: "SEO", group: "shopper" },
  { id: "legal", label: "Tax and legal", group: "legal" },
  { id: "amazon", label: "Amazon", group: "amazon" },
];

/** The headings with the sections this person sees under each; a heading with none is left out. */
export function grouped(sections: typeof SECTIONS) {
  return GROUPS.map((g) => ({ ...g, sections: sections.filter((s) => s.group === g.id) })).filter((g) => g.sections.length > 0);
}

/** The heading a section sits under. */
export function groupOf(id: SectionId) {
  const g = SECTIONS.find((s) => s.id === id)?.group;
  return GROUPS.find((x) => x.id === g) ?? GROUPS[0];
}

export type SectionId = "basics" | "images" | "lookbook" | "variants" | "prices" | "costs" | "stock" | "batches" | "seo" | "story" | "fit" | "pairs" | "legal" | "amazon";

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
  SMALL_PHOTO: "images",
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

/** Readiness codes fixed outside the sections, by the id of the panel that fixes them (E3c). */
const CODE_PANEL: Record<string, string> = { NO_CATEGORY: "where-it-shows-panel" };

/** The page address piece a readiness item jumps to: its panel, else its section. */
export function itemAnchor(item: Pick<ReadinessItem, "code" | "section">): string {
  return CODE_PANEL[item.code] ?? sectionAnchor(sectionFor(item));
}

/** The page address piece that scrolls to a section. */
export function sectionAnchor(id: SectionId): string {
  return `section-${id}`;
}

/** Items still needed to publish, then the quiet warnings. */
export function splitReadiness(items: readonly ReadinessItem[]): { required: ReadinessItem[]; warnings: ReadinessItem[] } {
  return { required: items.filter((i) => i.level === "required"), warnings: items.filter((i) => i.level === "warning") };
}
