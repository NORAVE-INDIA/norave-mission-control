/** Formatting rules: 12 hour time with uppercase AM/PM, dates like 12 Nov 2026. */
const time = new Intl.DateTimeFormat("en-IN", { hour: "numeric", minute: "2-digit", second: "2-digit", hour12: true });
const dateFmt = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric" });

export function formatTime(d: Date): string {
  return time.format(d).replace(/\s?(am|pm)$/i, (m) => ` ${m.trim().toUpperCase()}`);
}

export function formatDate(d: Date): string {
  return dateFmt.format(d);
}

/** 45 seconds, 12 minutes, 3 hours 5 minutes, 2 days 4 hours. */
export function formatUptime(totalSeconds: number): string {
  const s = Math.max(0, Math.floor(totalSeconds));
  const d = Math.floor(s / 86400);
  const h = Math.floor((s % 86400) / 3600);
  const m = Math.floor((s % 3600) / 60);
  const plural = (n: number, w: string) => `${n} ${w}${n === 1 ? "" : "s"}`;
  if (d > 0) return h > 0 ? `${plural(d, "day")} ${plural(h, "hour")}` : plural(d, "day");
  if (h > 0) return m > 0 ? `${plural(h, "hour")} ${plural(m, "minute")}` : plural(h, "hour");
  if (m > 0) return plural(m, "minute");
  return plural(s, "second");
}

const IST = "Asia/Kolkata";
const clockFmt = new Intl.DateTimeFormat("en-IN", { hour: "numeric", minute: "2-digit", hour12: true, timeZone: IST });
const dateIstFmt = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric", timeZone: IST });

function upperMeridiem(text: string): string {
  return text.replace(/\s?(am|pm)$/i, (m) => ` ${m.trim().toUpperCase()}`);
}

/** 3:45 PM, IST. */
export function formatClock(d: Date): string {
  return upperMeridiem(clockFmt.format(d));
}

/** 12 Nov 2026, IST. */
export function formatDateIst(d: Date): string {
  return dateIstFmt.format(d);
}

/** "12 Dec 2026" from a "2026-12-12" day (a longer date and time is cut to its day), read in IST. */
export function formatDay(day: string): string {
  return day ? formatDateIst(new Date(`${day.slice(0, 10)}T00:00:00+05:30`)) : "";
}

/** 12 Nov 2026, 3:45 PM, IST. */
export function formatDateTime(d: Date): string {
  return `${formatDateIst(d)}, ${formatClock(d)}`;
}

/** The date and time of an API timestamp, or a dash when it is empty or not a date. */
export function formatStamp(iso: string | null | undefined): string {
  if (!iso) return "Never";
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "Unknown" : formatDateTime(d);
}

const clockSecFmt = new Intl.DateTimeFormat("en-IN", { hour: "numeric", minute: "2-digit", second: "2-digit", hour12: true, timeZone: IST });

/** 3:45:09 PM, IST. */
export function formatClockSeconds(d: Date): string {
  return upperMeridiem(clockSecFmt.format(d));
}
