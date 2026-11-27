export type ThemeMode = "light" | "dark";

const THEME_STORAGE_KEY = "waygate.theme";
const SIDEBAR_STORAGE_KEY = "waygate.sidebar.collapsed";

export function detectSidebarCollapsed(): boolean {
  if (typeof window === "undefined") {
    return false;
  }
  try {
    return window.localStorage.getItem(SIDEBAR_STORAGE_KEY) === "1";
  } catch {
    return false;
  }
}

export function applySidebarCollapsed(collapsed: boolean): void {
  if (typeof window === "undefined") {
    return;
  }
  try {
    window.localStorage.setItem(SIDEBAR_STORAGE_KEY, collapsed ? "1" : "0");
  } catch {
    // Ignore storage write failures.
  }
}

export function detectInitialTheme(): ThemeMode {
  if (typeof window === "undefined") {
    return "dark";
  }
  try {
    const saved = window.localStorage.getItem(THEME_STORAGE_KEY);
    if (saved === "light" || saved === "dark") {
      return saved;
    }
  } catch {
    // Ignore storage access errors in restricted browsing contexts.
  }
  if (
    typeof window.matchMedia === "function" &&
    window.matchMedia("(prefers-color-scheme: light)").matches
  ) {
    return "light";
  }
  return "dark";
}

export function applyTheme(theme: ThemeMode): void {
  if (typeof document !== "undefined") {
    document.documentElement.setAttribute("data-theme", theme);
  }
  if (typeof window !== "undefined") {
    try {
      window.localStorage.setItem(THEME_STORAGE_KEY, theme);
    } catch {
      // Ignore storage write failures.
    }
  }
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) {
    return "0 B";
  }
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  let value = bytes;
  let idx = 0;
  while (value >= 1024 && idx < units.length - 1) {
    value /= 1024;
    idx += 1;
  }
  const decimals = idx === 0 ? 0 : value >= 100 ? 0 : value >= 10 ? 1 : 2;
  return `${value.toFixed(decimals)} ${units[idx]}`;
}

export function formatBps(bytesPerSec: number): string {
  if (!Number.isFinite(bytesPerSec) || bytesPerSec <= 0) {
    return "0 B/s";
  }
  return `${formatBytes(bytesPerSec)}/s`;
}

export function formatPercent(value: number): string {
  if (!Number.isFinite(value) || value < 0) {
    return "0.0%";
  }
  const clamped = Math.min(value, 100);
  return `${clamped.toFixed(1)}%`;
}

export function formatDateTime(value?: string | null): string {
  if (!value) {
    return "—";
  }
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) {
    return value;
  }
  const yyyy = parsed.getUTCFullYear();
  const mm = String(parsed.getUTCMonth() + 1).padStart(2, "0");
  const dd = String(parsed.getUTCDate()).padStart(2, "0");
  const hh = String(parsed.getUTCHours()).padStart(2, "0");
  const min = String(parsed.getUTCMinutes()).padStart(2, "0");
  const ss = String(parsed.getUTCSeconds()).padStart(2, "0");
  return `${yyyy}-${mm}-${dd} ${hh}:${min}:${ss} UTC`;
}

export function formatShortTime(unixSeconds: number, range: string): string {
  if (!Number.isFinite(unixSeconds) || unixSeconds <= 0) {
    return "";
  }
  const d = new Date(unixSeconds * 1000);
  const hh = String(d.getHours()).padStart(2, "0");
  const mm = String(d.getMinutes()).padStart(2, "0");
  if (range === "7d") {
    const mon = String(d.getMonth() + 1).padStart(2, "0");
    const day = String(d.getDate()).padStart(2, "0");
    return `${mon}-${day} ${hh}:00`;
  }
  return `${hh}:${mm}`;
}

export function formatChartTooltipTime(unixSeconds: number, range: string): string {
  if (!Number.isFinite(unixSeconds) || unixSeconds <= 0) {
    return "";
  }
  const d = new Date(unixSeconds * 1000);
  const hh = String(d.getHours()).padStart(2, "0");
  const mm = String(d.getMinutes()).padStart(2, "0");
  if (range === "7d" || range === "24h") {
    const mon = String(d.getMonth() + 1).padStart(2, "0");
    const day = String(d.getDate()).padStart(2, "0");
    return `${day}.${mon} ${hh}:${mm}`;
  }
  return `${hh}:${mm}`;
}

export function formatLocalClock(timestampMs?: number | null): string {
  if (!timestampMs || !Number.isFinite(timestampMs)) {
    return "";
  }
  const d = new Date(timestampMs);
  if (Number.isNaN(d.getTime())) {
    return "";
  }
  const hh = String(d.getHours()).padStart(2, "0");
  const mm = String(d.getMinutes()).padStart(2, "0");
  const ss = String(d.getSeconds()).padStart(2, "0");
  return `${hh}:${mm}:${ss}`;
}

export function formatRtt(ms?: number | null): string {
  if (ms === null || ms === undefined || !Number.isFinite(ms)) {
    return "—";
  }
  return `${Math.round(ms)} ms`;
}

export function calcUsagePercent(used: number, limit: number): number {
  if (!Number.isFinite(limit) || limit <= 0) {
    return 0;
  }
  if (!Number.isFinite(used) || used <= 0) {
    return 0;
  }
  return Math.min(100, Math.round((used / limit) * 1000) / 10);
}

export function shortHash(hash?: string | null, length = 12): string {
  if (!hash) {
    return "—";
  }
  return hash.length > length ? `${hash.slice(0, length)}…` : hash;
}

export function addDaysISO(baseIso: string | null | undefined, days: number): string {
  const now = Date.now();
  const parsed = baseIso ? Date.parse(baseIso) : Number.NaN;
  const start = Number.isFinite(parsed) && parsed > now ? parsed : now;
  return new Date(start + days * 24 * 60 * 60 * 1000).toISOString();
}

export function toDatetimeLocalValue(iso?: string | null): string {
  if (!iso) {
    return "";
  }
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) {
    return "";
  }
  const yyyy = d.getUTCFullYear();
  const mm = String(d.getUTCMonth() + 1).padStart(2, "0");
  const dd = String(d.getUTCDate()).padStart(2, "0");
  const hh = String(d.getUTCHours()).padStart(2, "0");
  const min = String(d.getUTCMinutes()).padStart(2, "0");
  return `${yyyy}-${mm}-${dd}T${hh}:${min}`;
}

export function fromDatetimeLocalValue(localValue: string): string | null {
  const trimmed = localValue.trim();
  if (!trimmed) {
    return null;
  }
  // Treat timezone-naive datetime-local inputs as UTC for deterministic server-side timestamps.
  let normalized: string;
  if (/(?:[Zz]|[+-]\d{2}:\d{2})$/.test(trimmed)) {
    normalized = trimmed;
  } else if (/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(trimmed)) {
    normalized = `${trimmed}:00Z`;
  } else if (/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?$/.test(trimmed)) {
    normalized = `${trimmed}Z`;
  } else {
    normalized = trimmed;
  }
  const parsed = new Date(normalized);
  if (Number.isNaN(parsed.getTime())) {
    return null;
  }
  return parsed.toISOString();
}

const ALLOWED_QR_SVG_TAGS = new Set([
  "svg",
  "rect",
  "path",
  "g",
  "circle",
  "polygon",
  "title",
  "desc"
]);

/**
 * Validates and encodes an SVG string into an inert data:image/svg+xml URI
 * for rendering inside <img src={...} />, enforcing a strict geometric SVG
 * tag allowlist and blocking scripts, event handlers, and external references.
 */
export function toSafeSvgDataUri(rawSvg?: string | null): string | null {
  if (!rawSvg) {
    return null;
  }
  let trimmed = rawSvg.trim();
  // Strip an optional XML declaration preamble if present.
  if (trimmed.startsWith("<?xml")) {
    const endDecl = trimmed.indexOf("?>");
    if (endDecl < 0) {
      return null;
    }
    trimmed = trimmed.slice(endDecl + 2).trim();
  }
  if (!trimmed.startsWith("<svg") || !trimmed.endsWith("</svg>")) {
    return null;
  }
  const lower = trimmed.toLowerCase();
  const forbiddenSubstrings = [
    "<!doctype",
    "<!entity",
    "<script",
    "javascript:",
    "vbscript:",
    "data:",
    "http://",
    "https://",
    "url(",
    "@import",
    "href=",
    "xlink:href="
  ];
  for (const pattern of forbiddenSubstrings) {
    // Allow standard SVG XML namespace declaration only on <svg xmlns="http://www.w3.org/2000/svg">.
    if (pattern === "http://") {
      const withoutStdNs = lower.replace(
        /xmlns=["']http:\/\/www\.w3\.org\/2000\/svg["']/g,
        ""
      );
      if (withoutStdNs.includes("http://")) {
        return null;
      }
      continue;
    }
    if (lower.includes(pattern)) {
      return null;
    }
  }
  // Reject any inline event handler attributes such as on...=
  if (/[\s/]on[a-z]+\s*=/i.test(trimmed)) {
    return null;
  }
  // Enforce strict element tag allowlist across the entire SVG document.
  const tagMatches = trimmed.matchAll(/<\s*\/?\s*([a-zA-Z][a-zA-Z0-9:_-]*)/g);
  let sawSvg = false;
  for (const match of tagMatches) {
    const tag = match[1].toLowerCase();
    if (!ALLOWED_QR_SVG_TAGS.has(tag)) {
      return null;
    }
    if (tag === "svg") {
      sawSvg = true;
    }
  }
  if (!sawSvg) {
    return null;
  }
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(trimmed)}`;
}

/**
 * Validates that a URL is strictly http:// or https:// before using in an anchor href.
 */
export function toSafeHttpUrl(rawUrl?: string | null): string | null {
  if (!rawUrl) {
    return null;
  }
  const trimmed = rawUrl.trim();
  if (!trimmed) {
    return null;
  }
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol === "https:" || parsed.protocol === "http:") {
      return parsed.toString();
    }
    return null;
  } catch {
    return null;
  }
}

export async function copyTextToClipboard(text: string): Promise<boolean> {
  if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // Fall through to textarea fallback.
    }
  }
  if (typeof document === "undefined") {
    return false;
  }
  try {
    const textarea = document.createElement("textarea");
    textarea.value = text;
    textarea.setAttribute("readonly", "true");
    textarea.style.position = "fixed";
    textarea.style.opacity = "0";
    document.body.appendChild(textarea);
    textarea.select();
    const ok = document.execCommand("copy");
    document.body.removeChild(textarea);
    return ok;
  } catch {
    return false;
  }
}
