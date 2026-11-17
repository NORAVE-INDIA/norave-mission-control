"use client";

import {
  THEME_CHANGE_EVENT,
  THEME_COOKIE,
  isThemePreference,
  resolveTheme,
  type ResolvedTheme,
  type ThemePreference,
} from "./theme";

/** Current preference, as set on <html> by the theme script. */
export function getThemePreference(): ThemePreference {
  const v = document.documentElement.getAttribute("data-theme-pref");
  return isThemePreference(v) ? v : "system";
}

/** Saves the choice for a year and applies it at once, everywhere on the page. */
export function setThemePreference(pref: ThemePreference): void {
  const d = document.documentElement;
  const deviceIsDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
  d.setAttribute("data-theme-pref", pref);
  d.setAttribute("data-theme", resolveTheme(pref, deviceIsDark));
  const secure = window.location.protocol === "https:" ? "; Secure" : "";
  document.cookie = `${THEME_COOKIE}=${pref}; Path=/; Max-Age=31536000; SameSite=Lax${secure}`;
  window.dispatchEvent(new Event(THEME_CHANGE_EVENT));
}

export function subscribeTheme(onChange: () => void): () => void {
  window.addEventListener(THEME_CHANGE_EVENT, onChange);
  return () => window.removeEventListener(THEME_CHANGE_EVENT, onChange);
}

/** The theme on screen right now, also when "Device" picked it. */
export function getResolvedTheme(): ResolvedTheme {
  return document.documentElement.getAttribute("data-theme") === "dark" ? "dark" : "light";
}

/** Calls back whenever the theme on screen changes, whatever changed it. */
export function subscribeResolvedTheme(onChange: () => void): () => void {
  const mo = new MutationObserver(onChange);
  mo.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
  return () => mo.disconnect();
}
