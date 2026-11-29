// Small display helpers, shared by the pages.

export function dateTime(iso: string): string {
  return new Date(iso).toLocaleString(undefined, {
    year: "numeric", month: "short", day: "2-digit", hour: "2-digit", minute: "2-digit", second: "2-digit",
  });
}

export function num(n: number | null | undefined): string {
  return n == null ? "–" : n.toLocaleString();
}

// Check durations arrive as nanoseconds (duration_ns).
export function duration(ns: number): string {
  if (ns < 1e6) return `${(ns / 1e3).toFixed(0)} µs`;
  if (ns < 1e9) return `${(ns / 1e6).toFixed(1)} ms`;
  return `${(ns / 1e9).toFixed(2)} s`;
}

export function shortHash(h: string | undefined): string {
  return h ? `${h.slice(0, 12)}…` : "–";
}

// Dates for <input type="date"> and the report API: YYYY-MM-DD.
export function isoDay(d: Date): string {
  return d.toISOString().slice(0, 10);
}

export function thisMonth(): string {
  return new Date().toISOString().slice(0, 7);
}
