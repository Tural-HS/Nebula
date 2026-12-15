// Wall-clock times in a workspace's time zone (ADR-0126): request deadlines
// are shown and entered to the minute in the workspace zone (Asia/Baku for
// FinTez), whatever zone the browser is in.
import { activeLocale, type Locale } from "../i18n/locale";

const AZ_MONTHS = ["yan", "fev", "mar", "apr", "may", "iyn", "iyl", "avq", "sen", "okt", "noy", "dek"] as const;

interface Parts {
  year: number;
  month: number; // 1-12
  day: number;
  hour: number;
  minute: number;
}

const pad = (n: number) => String(n).padStart(2, "0");

function validZone(tz: string | undefined): string {
  if (!tz) return "UTC";
  try {
    new Intl.DateTimeFormat("en-US", { timeZone: tz });
    return tz;
  } catch {
    return "UTC";
  }
}

/** The wall-clock parts of an instant in a zone. */
export function partsIn(d: Date, tz: string | undefined): Parts {
  const f = new Intl.DateTimeFormat("en-US", {
    timeZone: validZone(tz),
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  });
  const get = (type: string) => Number(f.formatToParts(d).find((p) => p.type === type)?.value ?? "0");
  return { year: get("year"), month: get("month"), day: get("day"), hour: get("hour") % 24, minute: get("minute") };
}

/** "2026-12-16T10:00" for a datetime-local input showing the instant in the zone. */
export function toZonedInput(iso: string, tz: string | undefined): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const p = partsIn(d, tz);
  return `${String(p.year)}-${pad(p.month)}-${pad(p.day)}T${pad(p.hour)}:${pad(p.minute)}`;
}

/** The instant (ISO, UTC) of a datetime-local value read as wall time in the zone; null if invalid. */
export function fromZonedInput(value: string, tz: string | undefined): string | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})$/.exec(value);
  if (!m) return null;
  const [y, mo, d, h, mi] = m.slice(1).map(Number) as [number, number, number, number, number];
  const wall = Date.UTC(y, mo - 1, d, h, mi);
  // The zone's offset at that wall time; a second pass settles DST edges.
  let guess = wall;
  for (let i = 0; i < 2; i++) {
    const p = partsIn(new Date(guess), tz);
    const seen = Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute);
    guess += wall - seen;
  }
  const out = new Date(guess);
  return Number.isNaN(out.getTime()) ? null : out.toISOString();
}

/** "16 dek 2026, 10:00" in the zone, to the minute. */
export function formatZoned(iso: string, tz: string | undefined, locale: Locale = activeLocale()): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "—";
  if (locale === "az") {
    const p = partsIn(d, tz);
    return `${String(p.day)} ${AZ_MONTHS[p.month - 1] ?? ""} ${String(p.year)}, ${pad(p.hour)}:${pad(p.minute)}`;
  }
  const bcp = { en: "en-GB", tr: "tr-TR", ru: "ru-RU" }[locale];
  return new Intl.DateTimeFormat(bcp, {
    timeZone: validZone(tz),
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).format(d);
}

/** Working minutes as "h:mm", e.g. 125 → "2:05". */
export function formatWorkMinutes(min: number): string {
  const m = Math.max(0, Math.round(min));
  return `${String(Math.floor(m / 60))}:${pad(m % 60)}`;
}
