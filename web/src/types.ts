// The shapes the admin API returns. They mirror the Go structs (json tags),
// so a renamed field shows up here as a type error, not a blank cell.

export type RiskTier = "minimal" | "limited" | "high" | "unacceptable";

export interface AISystem {
  id: string;
  name: string;
  owner: string;
  purpose: string;
  risk_tier: RiskTier;
  status: string;
  created_at: string;
  rate_limit_rpm: number | null;
  monthly_token_budget: number | null;
}

export interface TraceStep {
  check: string;
  action: string;
  reason?: string;
  duration_ns: number;
}

export interface AuditEntry {
  id: number;
  created_at: string;
  request_id: string;
  ai_system_id: string;
  ai_system_name: string;
  model: string;
  provider?: string;
  region?: string;
  policy_version?: string;
  action: string;
  check?: string;
  reason?: string;
  trace: TraceStep[] | null;
  request_hash: string;
  forwarded_hash?: string;
  prev_hash: string;
  hash: string;
}

export interface ChainCheck {
  ok: boolean;
  checked: number;
  broken_at?: number;
  problem?: string;
}

export interface UsageRow {
  ai_system_id: string;
  ai_system_name: string;
  requests: number;
  prompt_tokens: number;
  completion_tokens: number;
  total_tokens: number;
  monthly_token_budget: number | null;
}

export interface Count {
  name: string;
  count: number;
}

export interface Report {
  generated_at: string;
  from: string;
  to: string;
  ai_system: { id: string; name: string; owner: string; purpose: string; risk_tier: RiskTier; status: string };
  requests: { total: number; by_decision: Record<string, number>; stopped_by: Count[] | null; top_reasons: Count[] | null };
  personal_data: { requests_with_redactions: number; values_by_kind: Record<string, number> | null };
  routing: { model: string; provider: string; region: string; requests: number }[] | null;
  human_oversight: {
    approvals: Count[] | null;
    median_time_to_decision?: string;
    reviewers: { name: string; approved: number; rejected: number }[] | null;
    decisions_in_audit_log: number;
  };
  usage: { total_tokens: number; monthly_token_budget: number | null };
  integrity: { chain_ok: boolean; entries_checked: number; problem?: string; chain_head_id: number; chain_head_hash: string };
  evidence: { regulation: string; article: string; topic: string; see: string }[];
  disclaimer: string;
  hash: string;
}

// Review (Module 10). A reviewer sees the redacted content that was held
// and decides on exactly that: content_hash goes back as seen_hash.
export type ApprovalStatus = "pending" | "approved" | "rejected" | "used";

export interface Approval {
  id: string;
  kind: "request" | "tool_calls";
  request_id: string;
  ai_system_id: string;
  ai_system: string;
  status: ApprovalStatus;
  expired: boolean;
  content_hash: string;
  created_at: string;
  expires_at: string;
  decided_by?: string;
  decided_at?: string;
  note?: string;
  used_at?: string;
}

export interface HeldContent {
  ai_system: string;
  model: string;
  held_because: string;
  messages: { role: string; text: string }[];
  tool_calls?: { name: string; arguments: string }[];
}
