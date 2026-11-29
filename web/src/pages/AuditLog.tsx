import { useMemo, useState } from "react";
import { api } from "../api";
import { ActionBadge, Card, ErrorNote, Loading } from "../components/ui";
import { useLoad } from "../components/useLoad";
import { dateTime, duration, shortHash } from "../format";
import type { AuditEntry } from "../types";

// The audit log, newest first. Filters work on the entries already loaded;
// the gateway returns at most 500 at a time.
export function AuditLog() {
  const [limit, setLimit] = useState(100);
  const audit = useLoad(() => api.audit(limit), [limit]);
  const [system, setSystem] = useState("");
  const [action, setAction] = useState("");
  const [search, setSearch] = useState("");
  const [open, setOpen] = useState<AuditEntry | null>(null);

  const entries = audit.data ?? [];
  const systems = useMemo(() => [...new Set(entries.map((e) => e.ai_system_name).filter(Boolean))].sort(), [entries]);
  const actions = useMemo(() => [...new Set(entries.map((e) => e.action))].sort(), [entries]);

  const shown = entries.filter(
    (e) =>
      (!system || e.ai_system_name === system) &&
      (!action || e.action === action) &&
      (!search || e.request_id.includes(search.trim()) || (e.reason ?? "").toLowerCase().includes(search.trim().toLowerCase())),
  );

  return (
    <Card
      title="Entries, newest first"
      right={
        <div className="filters">
          <select aria-label="AI system" value={system} onChange={(e) => setSystem(e.target.value)}>
            <option value="">All systems</option>
            {systems.map((s) => <option key={s}>{s}</option>)}
          </select>
          <select aria-label="Action" value={action} onChange={(e) => setAction(e.target.value)}>
            <option value="">All actions</option>
            {actions.map((a) => <option key={a}>{a}</option>)}
          </select>
          <input aria-label="Search" placeholder="Request ID or reason" value={search} onChange={(e) => setSearch(e.target.value)} />
          <select aria-label="How many" value={limit} onChange={(e) => setLimit(Number(e.target.value))}>
            {[50, 100, 200, 500].map((n) => <option key={n} value={n}>last {n}</option>)}
          </select>
          <button className="ghost" onClick={audit.reload}>Refresh</button>
        </div>
      }
    >
      {audit.loading && <Loading />}
      {audit.error && <ErrorNote message={audit.error} />}
      {audit.data && (
        <>
          <p className="muted small">{shown.length} of {entries.length} entries. Click a row for the details.</p>
          <table className="clickable">
            <thead>
              <tr>
                <th>Time</th>
                <th>AI system</th>
                <th>Model</th>
                <th>Decision</th>
                <th>Check</th>
                <th>Reason</th>
              </tr>
            </thead>
            <tbody>
              {shown.map((e) => (
                <tr key={e.id} onClick={() => setOpen(open?.id === e.id ? null : e)} className={open?.id === e.id ? "selected" : ""}>
                  <td className="nowrap">{dateTime(e.created_at)}</td>
                  <td className="strong">{e.ai_system_name || "–"}</td>
                  <td className="mono">{e.model || "–"}</td>
                  <td><ActionBadge action={e.action} /></td>
                  <td>{e.check || "–"}</td>
                  <td className="reason">{e.reason || "–"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
      {open && <Detail entry={open} onClose={() => setOpen(null)} />}
    </Card>
  );
}

function Detail({ entry, onClose }: { entry: AuditEntry; onClose: () => void }) {
  return (
    <aside className="detail" aria-label="Audit entry details">
      <header className="card-head">
        <h3>Entry #{entry.id}</h3>
        <button className="ghost" onClick={onClose}>Close</button>
      </header>
      <dl>
        <dt>Request ID</dt><dd className="mono">{entry.request_id}</dd>
        <dt>Time</dt><dd>{dateTime(entry.created_at)}</dd>
        <dt>AI system</dt><dd>{entry.ai_system_name || "–"}</dd>
        <dt>Provider / region</dt><dd>{entry.provider ? `${entry.provider} (${entry.region ?? "?"})` : "–"}</dd>
        <dt>Policy version</dt><dd className="mono">{entry.policy_version || "–"}</dd>
        <dt>Decision</dt><dd><ActionBadge action={entry.action} /> {entry.check && <>by <b>{entry.check}</b></>}</dd>
        <dt>Reason</dt><dd>{entry.reason || "–"}</dd>
        <dt>Request hash</dt><dd className="mono" title={entry.request_hash}>{shortHash(entry.request_hash)}</dd>
        <dt>Forwarded hash</dt><dd className="mono" title={entry.forwarded_hash}>{shortHash(entry.forwarded_hash)}</dd>
        <dt>Chain</dt><dd className="mono" title={`${entry.prev_hash} → ${entry.hash}`}>{shortHash(entry.prev_hash)} → {shortHash(entry.hash)}</dd>
      </dl>
      {entry.trace && entry.trace.length > 0 && (
        <>
          <h4>Checks, in order</h4>
          <table>
            <thead><tr><th>Check</th><th>Result</th><th className="n">Time</th><th>Note</th></tr></thead>
            <tbody>
              {entry.trace.map((s, i) => (
                <tr key={i}>
                  <td>{s.check}</td>
                  <td><ActionBadge action={s.action} /></td>
                  <td className="n">{duration(s.duration_ns)}</td>
                  <td className="muted">{s.reason || ""}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
    </aside>
  );
}
