import { Aperture, BellRing, BookOpen, DoorOpen, FileText, Grid2x2, Image as ImageIcon, LayoutTemplate, Minus, Sparkles, Star, Type, UserRound, type LucideIcon, LayoutGrid } from "lucide-react";

/** The most each part of a page may hold. Mirrors the limits in backend/internal/site/pages_types.go: change both together. */
export const LIMITS = {
  pages: 30,
  sections: 20,
  pageTitle: 80,
  seoTitle: 70,
  seoDescription: 160,
  slugMin: 2,
  slugMax: 60,
  productSlug: 80,
  eyebrow: 40,
  headline: 120,
  heroBody: 600,
  sectionHeading: 120,
  lookbookHeading: 80,
  textBody: 2000,
  signupWords: 400,
  /** The words beside a signup's offers box. */
  offersBox: 120,
  docBody: 30000,
  personName: 80,
  personRole: 60,
  personWords: 600,
  caption: 200,
  alt: 200,
  /** The few words under a story on the Journal. */
  excerpt: 200,
  ctaLabel: 30,
  /** The most pieces a products section shows; the rest are on the shop page. */
  showCount: 24,
} as const;

/** Store addresses a page may not take. "shipping-policy" is allowed. */
export const RESERVED_SLUGS: readonly string[] = ["contact", "products", "collections", "track", "cart", "checkout", "account", "search", "api", "media", "preview", "admin", "home", "pages", "journal", "women", "men", "shop"];

export const SECTION_TYPES = ["hero", "band", "featured", "products", "trending", "photo", "text", "lookbook", "document", "person", "tiles", "signup", "door", "journal"] as const;
export type SectionType = (typeof SECTION_TYPES)[number];

/** The kinds of page a section can be on: the men's front page, the women's front page, and any other page. */
export type PageKind = "home" | "women" | "page";

/** The fields a section can hold. A type keeps only its own when saved. */
export type SectionField = "eyebrow" | "headline" | "heading" | "body" | "cta" | "hat" | "product_slug" | "photo" | "caption" | "align" | "layout" | "count" | "view_all" | "button_label" | "offers" | "updated";

export type SectionKind = {
  type: SectionType;
  label: string;
  /** One plain line for the add section sheet. */
  description: string;
  icon: LucideIcon;
  fields: readonly SectionField[];
  /** A page can hold only one: one heavy scene is active at a time. */
  once: boolean;
  /** The kinds of page that can carry it. Left out, every one can. */
  only?: readonly PageKind[];
};

/** The one table of section types: the sheet, the cards, the saved fields and the one only rule all read it. */
export const SECTION_KINDS: readonly SectionKind[] = [
  { type: "hero", label: "Hero", description: "Big opening words with a button, beside the house hat.", icon: Sparkles, fields: ["eyebrow", "headline", "body", "cta", "hat"], once: true },
  { type: "band", label: "Band", description: "A slow line of product names across the page.", icon: Minus, fields: [], once: false },
  { type: "featured", label: "Featured product", description: "One product shown large.", icon: Star, fields: ["product_slug", "button_label"], once: false, only: ["home", "page"] },
  { type: "products", label: "Products", description: "The products on the store, as a grid or a list.", icon: LayoutGrid, fields: ["heading", "layout", "count", "view_all"], once: false },
  { type: "trending", label: "Trending", description: "The trending rail you set up under Trending.", icon: LayoutTemplate, fields: [], once: true },
  { type: "tiles", label: "Category tiles", description: "A photo tile for each category, using the cover set under Collections.", icon: Grid2x2, fields: ["heading", "view_all"], once: true },
  { type: "lookbook", label: "Lookbook", description: "A runway of the looks you set up under Lookbook.", icon: Aperture, fields: ["heading"], once: true },
  { type: "door", label: "Door to Women", description: "The way from the front page to the women's side, with a photo. It shows once that side is open to everyone.", icon: DoorOpen, fields: ["eyebrow", "heading", "button_label", "photo"], once: true, only: ["home"] },
  { type: "journal", label: "Journal", description: "The newest women's stories, with the way to the rest.", icon: BookOpen, fields: ["heading", "view_all"], once: true, only: ["women"] },
  { type: "photo", label: "Photo", description: "A full width photograph with a caption.", icon: ImageIcon, fields: ["photo", "caption"], once: false },
  { type: "text", label: "Text", description: "A heading and words, with an optional button.", icon: Type, fields: ["eyebrow", "heading", "body", "cta", "align"], once: false },
  { type: "person", label: "Person", description: "One person with a portrait, a role and a few words, like the partners on About.", icon: UserRound, fields: ["heading", "eyebrow", "body", "photo"], once: false },
  { type: "signup", label: "Signup", description: "The Notify me form for every new batch, not tied to one product.", icon: BellRing, fields: ["heading", "body", "button_label", "offers"], once: true },
  { type: "document", label: "Document", description: "A long reading page in parts, like Privacy or Terms, with a contents list.", icon: FileText, fields: ["heading", "updated", "body"], once: true },
];

export function kindOf(type: string): SectionKind | undefined {
  return SECTION_KINDS.find((k) => k.type === type);
}

export const sectionLabel = (type: string): string => kindOf(type)?.label ?? "Section";
