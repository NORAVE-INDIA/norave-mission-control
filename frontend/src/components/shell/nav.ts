import {
  ClipboardList,
  Activity,
  Aperture,
  BadgePercent,
  Banknote,
  Bot,
  Boxes,
  Factory,
  Flag,
  FileText,
  Filter,
  Footprints,
  Hammer,
  Handshake,
  Images,
  KeyRound,
  Landmark,
  Calculator,
  Layers,
  Link2,
  LayoutDashboard,
  LifeBuoy,
  ListChecks,
  SquareKanban,
  MapPinned,
  Megaphone,
  MessageSquareQuote,
  Package,
  PanelsTopLeft,
  Plug,
  Radio,
  ReceiptText,
  Ruler,
  ScanBarcode,
  ScrollText,
  SearchCheck,
  ShoppingBag,
  ShoppingBasket,
  Stamp,
  Star,
  Store,
  TrendingUp,
  Truck,
  type LucideIcon,
  UserCog,
  UserRound,
  Wallet,
  Wrench,
  PlugZap,
} from "lucide-react";

import type { Permission } from "@/features/auth/api/schemas";
import { sectionHref } from "@/features/site/lib/site-parts";

export type NavItem = {
  title: string;
  icon: LucideIcon;
  /** Set once the screen exists. Items without it show "Soon". */
  href?: string;
  /** The permission needed to see this item. Items without one are for everybody. */
  permission?: Permission;
  /** Other words people use for this page, so the search bar finds it by them too. */
  keywords?: string[];
  /** Cards inside the page with their own #part, so the search bar opens straight at them. */
  parts?: NavPart[];
};

/** One card inside a page: its heading and the id of its section (the page scrolls to #id), and the permission its card needs. */
export type NavPart = {
  title: string;
  id: string;
  keywords?: string[];
  permission?: Permission;
  /** Where the card opens when it is not a #part of the page, such as a tab ("/campaigns?tab=calendar"). */
  href?: string;
};

export type NavGroup = { label: string; items: NavItem[] };

/** Every area Mission Control will have, in the order of the build plan. */
export const NAV: NavGroup[] = [
  {
    label: "Today",
    items: [
      {
        title: "Dashboard",
        icon: LayoutDashboard,
        href: "/",
        permission: "dashboard.view",
        // The page's cards (D6), each with the permission its card needs; Team activity is found from the page itself.
        parts: [
          { title: "Needs you", id: "needs-you", keywords: ["to do", "waiting", "late"] },
          { title: "Sales", id: "sales", keywords: ["money", "orders", "margin", "average order"], permission: "orders.view" },
          { title: "Store", id: "store", keywords: ["live", "visits", "funnel", "list joins", "accounts"], permission: "analytics.view" },
          { title: "Visits", id: "visits", keywords: ["hours", "sources", "busiest", "men and women", "sides"], permission: "analytics.view" },
          { title: "Stock and batches", id: "stock-and-batches", keywords: ["batches", "running low", "purchase orders", "barcodes"], permission: "batches.view" },
          { title: "Helpful emails", id: "helpful-emails", keywords: ["journeys", "automatic emails", "switched off"], permission: "campaigns.view" },
          { title: "System", id: "system", keywords: ["health", "jobs", "backups", "services"] },
        ],
      },
      // The team board (Phase 12e): who is doing what.
      { title: "Board", icon: SquareKanban, href: "/board", permission: "board.view", keywords: ["tasks", "to do", "team"] },
    ],
  },
  {
    label: "Sell",
    items: [
      { title: "Orders", icon: ShoppingBag, href: "/orders", permission: "orders.view" },
      { title: "Delivery", icon: Truck, href: "/orders/delivery", permission: "orders.view" },
      // Help with this order (S10a1-3): the shoppers' tickets with their one month clock.
      { title: "Complaints", icon: LifeBuoy, href: "/complaints", permission: "support.view" },
      // Redeem codes (Phase 7): every role reads, owners and admins change.
      { title: "Discounts", icon: BadgePercent, href: "/discounts", permission: "catalog.view", keywords: ["codes", "coupons", "redeem", "creators", "code by product", "saving per product"] },
    ],
  },
  {
    label: "Catalog",
    items: [
      { title: "Products", icon: Package, href: "/products", permission: "catalog.view" },
      { title: "Collections", icon: Layers, href: "/collections", permission: "catalog.view" },
      { title: "Size charts", icon: Ruler, href: "/size-charts", permission: "catalog.view", keywords: ["size guide", "fit", "measurements"] },
      { title: "Barcodes", icon: ScanBarcode, href: "/barcodes", permission: "catalog.view", keywords: ["gs1", "ean", "labels", "sku codes"] },
      { title: "Batches", icon: Boxes, href: "/batches", permission: "batches.view" },
      // Purchase orders (Phase 12a): orders to makers; owners, admins, finance and operations.
      { title: "Purchase orders", icon: ClipboardList, href: "/purchase-orders", permission: "purchases.view", keywords: ["po", "orders to makers", "sourcing", "buy"] },
      // Reviews (Phase 8b): what buyers wrote; every role reads, owners, admins and editors answer.
      { title: "Reviews", icon: MessageSquareQuote, href: "/reviews", permission: "catalog.view", keywords: ["ratings", "stars", "feedback", "buyers", "approve"] },
    ],
  },
  {
    // Everything a shopper sees of the store around the products (E6, 18 Dec 2026).
    label: "Store look",
    items: [
      {
        // One item for the whole site (E5): its hub opens each part. Navigation and Brand and site were folded in here.
        title: "Site",
        icon: PanelsTopLeft,
        href: "/site",
        permission: "content.view",
        keywords: ["site content", "store words", "settings", "navigation", "brand and site", "look", "words on the store"],
        // Every card on the page, opening in the part that holds it, so search lands straight on it. site-parts.test.ts
        // fails when a card is added there without a line here.
        parts: ([
          { title: "Store mode", id: "mode", keywords: ["maintenance", "launch", "open", "closed"] },
          { title: "Store design", id: "design", keywords: ["new store", "redesign", "switch", "team"] },
          { title: "Brand", id: "brand", keywords: ["name", "tagline", "logo"] },
          { title: "Announcement bar", id: "announcement", keywords: ["banner", "top line"] },
          { title: "Visit counting notice", id: "notice", keywords: ["cookies", "consent"] },
          { title: "Notify me words", id: "notify", keywords: ["coming soon"] },
          { title: "Checkout words", id: "checkout", keywords: ["pay", "reassurance"] },
          { title: "New store words", id: "frame", keywords: ["dock", "deals", "search bar", "placeholder", "promise", "free delivery", "size exchange", "refund", "few left", "offer ends", "delivery and returns", "pre-order promise", "money back", "journal line", "other names", "search words"] },
          { title: "Home Screen app", id: "app", keywords: ["install", "web app", "add to home screen", "icon", "iphone", "dock"] },
          { title: "Menu", id: "menu", keywords: ["navigation", "links"] },
          { title: "Home page", id: "home", keywords: ["hero", "photograph"] },
          { title: "Footer", id: "footer", keywords: ["social links"] },
          { title: "Contact", id: "contact", keywords: ["phone", "email", "whatsapp"] },
          { title: "Fonts", id: "fonts", keywords: ["typeface", "type"] },
          { title: "Greys", id: "greys", keywords: ["colour", "color", "theme", "highlight", "red", "accent"] },
          { title: "Women's side", id: "women", keywords: ["women store", "her side", "open", "close", "girls", "pink", "colours", "ladies"] },
          { title: "Women's menu", id: "women-menu", keywords: ["women store", "links", "navigation"] },
          { title: "Women's search results", id: "women-search", keywords: ["women store", "seo", "google"] },
          { title: "Season look", id: "season", keywords: ["christmas", "new year", "festive", "holiday", "lights", "dates", "preview", "play midnight", "women's side"] },
          { title: "What the season did", id: "season-result", keywords: ["christmas", "new year", "festive", "visits at christmas", "what it did", "midnight", "result"] },
          { title: "Season words", id: "season-words", keywords: ["christmas", "new year", "festive headline", "closing line", "footer line", "ribbon", "greeting"] },
          { title: "Season words on the women's side", id: "season-words-women", keywords: ["christmas", "new year", "women store", "her side", "festive headline", "closing line", "ribbon", "greeting"] },
          { title: "Where the lights show", id: "season-lights", keywords: ["glow", "window", "midnight", "countdown", "new year button", "first piece", "lamps", "pearls", "header line", "diamond", "buttons", "rail", "ribbon", "bow", "garland", "fairy lights"] },
          { title: "Emails", id: "emails", keywords: ["mail", "order email"] },
          { title: "Redirects", id: "redirects", keywords: ["old address", "301"] },
          { title: "Search results", id: "seo", keywords: ["seo", "google", "sharing"] },
        ] satisfies NavPart[]).map((p) => ({ ...p, href: sectionHref(p.id) })),
      },
      { title: "Pages", icon: FileText, href: "/pages", permission: "content.view", parts: [{ title: "Women's front page", id: "women", href: "/pages/women", keywords: ["women store", "her side", "sections"] }] },
      { title: "Media", icon: Images, href: "/media", permission: "media.view" },
      { title: "Trending", icon: Star, href: "/trending", permission: "catalog.view", parts: [{ title: "Women's rail", id: "women", href: "/trending?side=women", keywords: ["women store", "her side", "star", "starred"] }] },
      { title: "Lookbook", icon: Aperture, href: "/looks", permission: "catalog.view", parts: [{ title: "Women's Lookbook", id: "women", href: "/looks?side=women", keywords: ["women store", "her side", "scenes", "closer photos"] }] },
      // Share links (Phase 17a): the lookbook or a collection at a private address.
      { title: "Share links", icon: Link2, href: "/share-links", permission: "catalog.view", keywords: ["share", "private link", "buyer", "press", "wholesale"] },
    ],
  },
  {
    label: "Visits",
    items: [
      { title: "Live", icon: Radio, href: "/live", permission: "analytics.view" },
      { title: "Visitors", icon: Footprints, href: "/visitors", permission: "analytics.view", keywords: ["men and women", "women's side", "men's side"] },
      { title: "Funnel", icon: Filter, href: "/funnel", permission: "analytics.view", keywords: ["men and women", "women's side", "men's side"] },
      { title: "Demand", icon: TrendingUp, href: "/demand", permission: "analytics.view" },
      { title: "Bags left", icon: ShoppingBasket, href: "/bags-left", permission: "analytics.view" },
      // What Google Search Console says about the store (R8b): clicks, times shown, the searches typed and the pages shown.
      { title: "Google search", icon: SearchCheck, href: "/google-search", permission: "analytics.view", keywords: ["search console", "seo", "clicks", "impressions", "ranking", "keywords", "ai answers"] },
    ],
  },
  {
    label: "People",
    items: [
      // People is the customers screen (Phase 6c): the old "Customers, Soon" item is gone, and searching "customers" finds it.
      { title: "People", icon: UserRound, href: "/people", permission: "people.view", keywords: ["customers", "shoppers", "accounts"] },
      { title: "Lists", icon: ListChecks, href: "/lists", permission: "people.view" },
      // Campaigns (Phase 15b): a sale, launch or season with its words, days, picture, pieces and photo prompt.
      {
        title: "Campaigns",
        icon: Flag,
        href: "/campaigns",
        permission: "campaigns.view",
        keywords: ["campaign", "sale", "launch", "offer", "season", "promotion", "calendar", "google calendar"],
        // The tabs (15e, 15f), so the search bar opens straight at them (15h).
        parts: [
          { title: "Calendar", id: "calendar", href: "/campaigns?tab=calendar", keywords: ["campaign calendar", "google calendar", "month"] },
          { title: "Journeys", id: "journeys", href: "/campaigns?tab=journeys", keywords: ["automatic emails", "abandoned checkout", "win back", "back in size", "back in stock", "price drop", "birthday", "welcome email", "batch opening"] },
        ],
      },
    ],
  },
  {
    label: "Money",
    items: [
      { title: "Invoices", icon: ReceiptText, href: "/invoices", permission: "invoices.view" },
      { title: "Seller details", icon: Stamp, href: "/invoices/seller", permission: "seller.view" },
      // Expenses (Phase 9b): owners, admins, finance and every partner; a partner without money rights changes only their own.
      { title: "Expenses", icon: Wallet, href: "/expenses", permission: "expenses.view", keywords: ["costs", "bills", "spend"] },
      // Partners (Phase 9a): owners, admins, finance and every partner read; only the owner changes them.
      // Vendors (Phase 11a): who NORAVÉ buys from or pays; money roles, operations and every partner see them.
      { title: "Vendors", icon: Factory, href: "/vendors", permission: "vendors.view", keywords: ["makers", "suppliers", "sellers", "gstin"] },
      { title: "Partners", icon: Handshake, href: "/partners", permission: "expenses.view", keywords: ["shares", "split", "owners"] },
      { title: "GST returns", icon: Landmark, href: "/invoices/gst-returns", permission: "invoices.view" },
      // Razorpay payouts (Phase 10): the money Razorpay pays into the bank, matched to orders.
      { title: "Razorpay payouts", icon: Banknote, href: "/payouts", permission: "money.view", keywords: ["settlements", "razorpay", "payouts", "bank", "fees"] },
      // Margin (Phase 13b): what each sale earned after the piece's cost, Razorpay's fee and refunds; money and costs roles.
      { title: "Margin", icon: TrendingUp, href: "/margin", permission: "costs.view", keywords: ["profit", "contribution", "cm1", "cm2", "earned"] },
      // Profit and loss (Phase 13c): month by month, then cash in and out; money and costs roles.
      { title: "Profit and loss", icon: Calculator, href: "/profit", permission: "costs.view", keywords: ["p&l", "pnl", "net profit", "cash", "ca", "accounts"] },
    ],
  },
  {
    label: "Channels",
    items: [
      { title: "Amazon", icon: Store, href: "/amazon", permission: "amazon.view" },
      { title: "Leads", icon: MapPinned, href: "/leads", permission: "leads.view" },
      { title: "Social media", icon: Megaphone },
    ],
  },
  {
    label: "Settings",
    items: [
      { title: "Vault", icon: KeyRound, href: "/vault", permission: "vault.view" },
      { title: "Team", icon: UserCog, href: "/team", permission: "team.view" },
      { title: "Audit log", icon: ScrollText, href: "/audit", permission: "audit.view" },
      { title: "Integrations", icon: Plug, href: "/integrations", permission: "integrations.view" },
      {
        title: "AI bots",
        icon: Bot,
        href: "/ai-bots",
        permission: "catalog.view",
        keywords: ["ai", "groq", "prompt", "seo writing"],
        parts: [
          { title: "AI models", id: "models", keywords: ["model", "groq", "llm", "bill reading"] },
          {
            title: "Searches shoppers sent",
            id: "search-log",
            href: "/ai-bots/shop_search#search-log",
            keywords: ["search log", "shop search", "ai searches", "wrong answers", "nothing found", "what shoppers searched"],
          },
        ],
      },
      {
        title: "Tools", icon: Wrench, href: "/tools", permission: "catalog.view",
        keywords: ["qr", "qr code", "visiting card", "business card", "barcode scanner"],
        parts: [
          { title: "QR code", id: "qr-code", href: "/tools/qr-code", keywords: ["qr", "store code"] },
          { title: "Visiting card", id: "visiting-card", href: "/tools/visiting-card", keywords: ["business card", "print card"] },
          { title: "Barcode scanner", id: "barcode-scanner", keywords: ["scan", "camera", "find a piece"] },
          { title: "Google Maps scraper", id: "google-maps", permission: "leads.manage", keywords: ["scrape", "shops", "suppliers", "places"] },
        ],
      },
      // Every member connects their own apps, so no permission (Phase 18).
      { title: "Connected apps", icon: PlugZap, href: "/connected-apps", keywords: ["mcp", "claude", "claude code", "chatgpt", "connector", "app address", "ai apps"] },
      { title: "System", icon: Activity, href: "/system", permission: "system.view" },
      // Local only: the GitHub builds page exists only under `next dev` on the owner's Mac. No permission on
      // purpose: it shows no business data, and every role signed in on that Mac may watch the builds.
      ...(process.env.NODE_ENV === "development" ? [{ title: "Builds", icon: Hammer, href: "/builds" }] : []),
    ],
  },
];

/** The most items one person pins (the server refuses more). */
export const MAX_PINS = 8;

/**
 * The pinned items this person may see, in the order they pinned them (Pinned pages). A pin for a page they may no
 * longer open, or one that no longer exists, is left out, and dropped for good at their next pin (togglePin).
 */
export function pinnedItems(groups: NavGroup[], pins: string[]): (NavItem & { href: string })[] {
  const byHref = new Map(groups.flatMap((g) => g.items).flatMap((i) => (i.href ? [[i.href, { ...i, href: i.href }] as const] : [])));
  return pins.flatMap((p) => byHref.get(p) ?? []);
}

/**
 * Where each menu item shows: Pinned first, then New (news not looked at yet, newest first), else its own group. A
 * pinned item with news stays in Pinned, so no item is ever drawn twice. `away` is every item not shown at home.
 */
export function placeItems(groups: NavGroup[], pins: string[], fresh: string[]) {
  const pinned = pinnedItems(groups, pins);
  const pinnedHrefs = new Set(pinned.map((i) => i.href));
  const fresher = pinnedItems(groups, fresh.filter((h) => !pinnedHrefs.has(h)));
  const away = new Set([...pinnedHrefs, ...fresher.map((i) => i.href)]);
  return { pinned, fresh: fresher, away };
}

/**
 * The pins after tapping one: unpinned when pinned, else added last. Pins this person cannot see are dropped, so they
 * never count towards the eight. Null when it would make more than eight.
 */
export function togglePin(groups: NavGroup[], pins: string[], href: string): string[] | null {
  const seen = pinnedItems(groups, pins).map((i) => i.href);
  if (seen.includes(href)) return seen.filter((h) => h !== href);
  return seen.length >= MAX_PINS ? null : [...seen, href];
}

/**
 * The one sidebar link to light for where the person is. A link with a #part (such as /site#menu) wins on
 * its own part of the page; otherwise the link whose page this is, or a page under it, the closest one winning (Seller
 * details at /invoices/seller, not Invoices).
 */
export function activeHref(hrefs: string[], pathname: string, hash: string): string | undefined {
  if (hash && hrefs.includes(pathname + hash)) return pathname + hash;
  const matches = hrefs.filter((h) => !h.includes("#") && (h === pathname || (h !== "/" && pathname.startsWith(`${h}/`))));
  return matches.sort((a, b) => b.length - a.length)[0];
}

/** The menu icon of the page at this address (E10a), so a page's title shows the same mark as its menu item. */
export function pageIcon(pathname: string, groups: NavGroup[] = NAV): LucideIcon | undefined {
  const items = groups.flatMap((g) => g.items);
  const href = activeHref(items.flatMap((i) => (i.href ? [i.href] : [])), pathname, "");
  return href ? items.find((i) => i.href === href)?.icon : undefined;
}
