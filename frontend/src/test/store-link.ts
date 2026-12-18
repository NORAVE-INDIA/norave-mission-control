import { screen, within } from "@testing-library/react";
import type { UserEvent } from "@testing-library/user-event";

import type { LinkTarget } from "@/features/site/api/schemas";

import type { Route } from "./api-mock";

/** The store pages the link picker lists in tests. */
export const STORE_PAGES: LinkTarget[] = [
  { kind: "page", label: "Home", href: "/" },
  { kind: "page", label: "Shop", href: "/shop" },
  { kind: "content", label: "About", href: "/pages/about" },
  { kind: "category", label: "Cowboy hats", href: "/collections/cowboy-hats", thumb_url: null },
  { kind: "product", label: "Classic Leather Belt", href: "/products/classic-leather-belt", thumb_url: null },
  { kind: "product", label: "Ranch Hat", href: "/products/ranch-hat", thumb_url: null },
  { kind: "product", label: "Old Belt", href: "/products/old-belt", thumb_url: null },
];

/** Answers GET /v1/site/links with the store pages. */
export const linksRoute =
  (items: LinkTarget[] = STORE_PAGES): Route =>
  (url) =>
    url.endsWith("/v1/site/links") ? [200, { items }] : undefined;

/** Opens a link field's picker and picks the store page with this name, as a person would. */
export async function pickStorePage(user: UserEvent, field: HTMLElement, name: string) {
  await user.click(field);
  const dialog = await screen.findByRole("dialog", { name: "Where this link goes" });
  await user.click(await within(dialog).findByRole("button", { name: new RegExp(`^${name}\\b`) }));
}
