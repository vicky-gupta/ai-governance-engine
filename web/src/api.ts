import type { AISystem, AuditEntry, ChainCheck, Report, UsageRow } from "./types";

// The admin token lives in sessionStorage: it is gone when the tab closes,
// and it is never written to localStorage or a cookie. Every call sends it
// as a bearer token, the same way the PowerShell examples do.
const TOKEN_KEY = "aigov.adminToken";

export function getToken(): string | null {
  try {
    return sessionStorage.getItem(TOKEN_KEY);
  } catch {
    return null;
  }
}

export function setToken(token: string | null) {
  try {
    if (token) sessionStorage.setItem(TOKEN_KEY, token);
    else sessionStorage.removeItem(TOKEN_KEY);
  } catch {
    // Storage blocked (private mode): the token only lasts until reload.
  }
}

// ApiError carries the gateway's own error message, so the page can show
// "invalid admin token" instead of "Request failed".
export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

// Called on 401 so the app can go back to the sign-in screen.
let onUnauthorized: () => void = () => {};
export function whenUnauthorized(f: () => void) {
  onUnauthorized = f;
}

async function call(path: string, init: RequestInit = {}, token = getToken()): Promise<Response> {
  const res = await fetch(path, {
    ...init,
    headers: { ...init.headers, Authorization: `Bearer ${token ?? ""}` },
  });
  if (res.ok) return res;

  let message = `${res.status} ${res.statusText}`;
  try {
    const body = await res.json();
    if (body?.error?.message) message = body.error.message;
  } catch {
    // not JSON; keep the status text
  }
  if (res.status === 401) onUnauthorized();
  throw new ApiError(res.status, message);
}

async function json<T>(path: string, init?: RequestInit): Promise<T> {
  return (await call(path, init)).json() as Promise<T>;
}

// checkToken tries a token before it is saved, so a typo is caught on the
// sign-in screen.
export async function checkToken(token: string): Promise<void> {
  await call("/admin/systems", {}, token);
}

export const api = {
  systems: () => json<{ data: AISystem[] }>("/admin/systems").then((r) => r.data),
  audit: (limit: number) => json<{ data: AuditEntry[] }>(`/admin/audit?limit=${limit}`).then((r) => r.data),
  verifyChain: () => json<ChainCheck>("/admin/audit/verify"),
  usage: (month: string) =>
    json<{ month: string; data: UsageRow[] | null }>(`/admin/usage?month=${month}`).then((r) => r.data ?? []),

  // Each report is sealed and recorded in the audit log by the gateway.
  report: (systemID: string, from: string, to: string) =>
    json<Report>(`/admin/reports/systems/${encodeURIComponent(systemID)}?from=${from}&to=${to}`),
  reportHTML: (systemID: string, from: string, to: string) =>
    call(`/admin/reports/systems/${encodeURIComponent(systemID)}?from=${from}&to=${to}&format=html`).then((r) => r.blob()),
  verifyReport: (reportJSON: string) =>
    json<{ intact: boolean; recorded: boolean }>("/admin/reports/verify", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: reportJSON,
    }),
};
