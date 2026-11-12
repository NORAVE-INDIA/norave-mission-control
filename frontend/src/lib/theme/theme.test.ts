import { beforeEach, describe, expect, it } from "vitest";

import { setDeviceDark } from "@/test/setup";

import { THEME_COOKIE, readThemeCookie, resolveTheme, themeScript } from "./theme";
import { getThemePreference, setThemePreference } from "./theme-store";

function runScript() {
  // The real script, exactly as it is put in <head>.
  new Function(themeScript)();
}

function clearCookie() {
  document.cookie = `${THEME_COOKIE}=; Path=/; Max-Age=0`;
}

describe("theme", () => {
  beforeEach(() => {
    clearCookie();
    document.documentElement.removeAttribute("data-theme");
    document.documentElement.removeAttribute("data-theme-pref");
    setDeviceDark(false);
  });

  it("resolves the device choice", () => {
    expect(resolveTheme("system", true)).toBe("dark");
    expect(resolveTheme("system", false)).toBe("light");
    expect(resolveTheme("light", true)).toBe("light");
    expect(resolveTheme("dark", false)).toBe("dark");
  });

  it("reads only valid cookie values", () => {
    expect(readThemeCookie(`a=1; ${THEME_COOKIE}=dark`)).toBe("dark");
    expect(readThemeCookie(`${THEME_COOKIE}=purple`)).toBe("system");
    expect(readThemeCookie("")).toBe("system");
  });

  it("script follows the device when nothing is saved", () => {
    setDeviceDark(true);
    runScript();
    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(document.documentElement.dataset.themePref).toBe("system");
  });

  it("script applies a saved choice over the device", () => {
    setDeviceDark(true);
    document.cookie = `${THEME_COOKIE}=light; Path=/`;
    runScript();
    expect(document.documentElement.dataset.theme).toBe("light");
  });

  it("script ignores a tampered cookie", () => {
    document.cookie = `${THEME_COOKIE}=<img>; Path=/`;
    runScript();
    expect(document.documentElement.dataset.theme).toBe("light");
    expect(document.documentElement.dataset.themePref).toBe("system");
  });

  it("switch saves and applies at once", () => {
    setThemePreference("dark");
    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(getThemePreference()).toBe("dark");
    expect(readThemeCookie(document.cookie)).toBe("dark");
    setDeviceDark(true);
    setThemePreference("system");
    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(readThemeCookie(document.cookie)).toBe("system");
  });
});
