import type { ReactNode } from "react";
import type { RiskTier } from "../types";

// Shared building blocks. Colours come from CSS classes (styles.css), so
// the same word always has the same colour: block is always rose.

export function RiskBadge({ tier }: { tier: RiskTier }) {
  return <span className={`badge risk-${tier}`}>{tier}</span>;
}

export function ActionBadge({ action }: { action: string }) {
  const kind = action.startsWith("admin.") ? "admin" : action;
  return <span className={`badge action-${kind}`}>{action}</span>;
}

export function Card({ title, children, right }: { title: string; children: ReactNode; right?: ReactNode }) {
  return (
    <section className="card">
      <header className="card-head">
        <h2>{title}</h2>
        {right}
      </header>
      {children}
    </section>
  );
}

export function Stat({ label, value, tone }: { label: string; value: ReactNode; tone?: "ok" | "warn" | "bad" }) {
  return (
    <div className={`stat ${tone ?? ""}`}>
      <div className="stat-value">{value}</div>
      <div className="stat-label">{label}</div>
    </div>
  );
}

export function Loading() {
  return <p className="muted">Loading…</p>;
}

export function ErrorNote({ message }: { message: string }) {
  return <p className="error" role="alert">{message}</p>;
}
