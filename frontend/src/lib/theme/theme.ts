/**
 * Theme choice shared by the theme script (runs before paint) and the switch.
 * The saved value is "light", "dark" or "system" (follow the device).
 */
export const THEME_COOKIE = "norave-mc-theme";
export const THEME_CHANGE_EVENT = "norave:theme";

export type ThemePreference = "light" | "dark" | "system";
export type ResolvedTheme = "light" | "dark";

export const THEME_PREFERENCES: readonly ThemePreference[] = ["light", "dark", "system"];

export function isThemePreference(v: unknown): v is ThemePreference {
  return v === "light" || v === "dark" || v === "system";
}

export function resolveTheme(pref: ThemePreference, deviceIsDark: boolean): ResolvedTheme {
  if (pref === "system") return deviceIsDark ? "dark" : "light";
  return pref;
}

/** Reads the saved preference from a cookie string ("a=1; norave-theme=dark"). */
export function readThemeCookie(cookie: string): ThemePreference {
  for (const part of cookie.split(";")) {
    const [k, v] = part.trim().split("=");
    if (k === THEME_COOKIE && isThemePreference(v)) return v;
  }
  return "system";
}

/**
 * The inline script placed in <head>. It must stay tiny, dependency free and
 * in sync with the functions above (covered by theme.test.ts).
 */
export const themeScript = `(function(){try{var d=document.documentElement,m=window.matchMedia("(prefers-color-scheme: dark)"),p="system",c=document.cookie.split(";");for(var i=0;i<c.length;i++){var kv=c[i].trim().split("=");if(kv[0]==="${THEME_COOKIE}"&&(kv[1]==="light"||kv[1]==="dark"||kv[1]==="system"))p=kv[1]}var a=function(){var t=p==="system"?(m.matches?"dark":"light"):p;d.setAttribute("data-theme",t);d.setAttribute("data-theme-pref",p)};a();m.addEventListener("change",function(){p=d.getAttribute("data-theme-pref")||p;if(p==="system")a()})}catch(e){}})();`;
