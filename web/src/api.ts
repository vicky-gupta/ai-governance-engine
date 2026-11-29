import type { AISystem, Approval, ApprovalStatus, AuditEntry, ChainCheck, HeldContent, Report, UsageRow } from "./types";

// Two kinds of people sign in. Compliance staff use the admin token
// (ADMIN_TOKEN) and see the records. Reviewers use their own reviewer
// token (aigovr_...) and decide on held requests; every decision carries
// their name into the audit log.
export type Role = "admin" | "reviewer";

// The token lives in sessionStorage: it is gone when the tab closes, and
// it is never written to localStorage or a cookie. Every call sends it as
// a bearer token, the same way the PowerShell examples do.
const TOKEN_KEY = "aigov.token";
const ROLE_KEY = "aigov.role";

export function getToken(): string | null {
  try {
    return sessionStorage.getItem(TOKEN_KEY);
  } catch {
    return null;
  }
}

export function getRole(): Role {
  try {
    return sessionStorage.getItem(ROLE_KEY) === "reviewer" ? "reviewer" : "admin";
  } catch {
    return "admin";
  }
}

export function setToken(token: string | null, role: Role = "admin") {
  try {
    if (token) {
      sessionStorage.setItem(TOKEN_KEY, token);
      sessionStorage.setItem(ROLE_KEY, role);
    } else {
      sessionStorage.removeItem(TOKEN_KEY);
      sessionStorage.removeItem(ROLE_KEY);
    }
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

// checkToken tries a token before it is saved, so a typo (or the wrong
// kind of token) is caught on the sign-in screen.
export async function checkToken(token: string, role: Role): Promise<void> {
  await call(role === "admin" ? "/admin/systems" : "/review/approvals", {}, token);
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
  // Reviewer calls. decide sends back the content_hash of what was shown:
  // if the content changed in the meantime, the gateway refuses (409).
  queue: (status: ApprovalStatus) =>
    json<{ data: Approval[] }>(`/review/approvals?status=${status}`).then((r) => r.data),
  approval: (id: string) =>
    json<{ approval: Approval; content: HeldContent }>(`/review/approvals/${encodeURIComponent(id)}`),
  decide: (id: string, approve: boolean, seenHash: string, note: string) =>
    json<Approval>(`/review/approvals/${encodeURIComponent(id)}/${approve ? "approve" : "reject"}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ seen_hash: seenHash, note }),
    }),

  verifyReport: (reportJSON: string) =>
    json<{ intact: boolean; recorded: boolean }>("/admin/reports/verify", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: reportJSON,
    }),
};
