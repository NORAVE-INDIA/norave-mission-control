import { BadgePercent, FileText, Flag, Link2, MessageSquareQuote, Package, RotateCcw, Ruler, Search, ShoppingBag, Sparkles, UserRound, Wallet, type LucideIcon } from "lucide-react";

import { NAV } from "@/components/shell/nav";

/** The icon for each kind of record. A kind not listed here still shows, with the search icon. */
export const KIND_ICON: Record<string, LucideIcon> = { products: Package, orders: ShoppingBag, returns: RotateCcw, reviews: MessageSquareQuote, people: UserRound, invoices: FileText, size_charts: Ruler, barcode: Package, codes: BadgePercent, creators: Sparkles, expenses: Wallet, share_links: Link2, campaigns: Flag };

const byHref = new Map(NAV.flatMap((g) => g.items).flatMap((i) => (i.href ? [[i.href, i.icon] as const] : [])));

/** A page's own menu icon, so a page found by search looks the same as in the sidebar. */
export function iconForHref(href: string): LucideIcon {
  return byHref.get(href) ?? byHref.get(href.split("#")[0]) ?? Search;
}
