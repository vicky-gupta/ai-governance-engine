import { useState, type ChangeEvent } from "react";
import { api } from "../api";
import { ActionBadge, Card, ErrorNote, Loading, Stat } from "../components/ui";
import { useLoad } from "../components/useLoad";
import { isoDay, num, shortHash } from "../format";
import type { Report } from "../types";

// Compliance reports (Module 12). Every report the gateway produces is
// sealed with a hash and recorded in the audit log, so generating one is
// the only thing on these pages that writes anything.
export function Reports() {
  const systems = useLoad(api.systems);
  const now = new Date();
  const [systemID, setSystemID] = useState("");
  const [from, setFrom] = useState(isoDay(new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), 1))));
  const [to, setTo] = useState(isoDay(new Date(now.getTime() + 86_400_000))); // to is exclusive: include today
  const [report, setReport] = useState<Report | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const chosen = systemID || systems.data?.[0]?.id || "";

  async function generate() {
    setBusy(true);
    setError(null);
    try {
      setReport(await api.report(chosen, from, to));
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  async function downloadPrintable() {
    setError(null);
    try {
      save(await api.reportHTML(chosen, from, to), `report-${from}-${to}.html`);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }

  return (
    <>
      <Card title="Compliance report">
        {systems.loading && <Loading />}
        {systems.error && <ErrorNote message={systems.error} />}
        {systems.data && (
          <div className="form-row">
            <label>
              AI system
              <select value={chosen} onChange={(e) => setSystemID(e.target.value)}>
                {systems.data.map((s) => <option key={s.id} value={s.id}>{s.name} ({s.risk_tier})</option>)}
              </select>
            </label>
            <label>
              From
              <input type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
            </label>
            <label>
              To (not included)
              <input type="date" value={to} onChange={(e) => setTo(e.target.value)} />
            </label>
            <button onClick={generate} disabled={busy || !chosen}>{busy ? "Generating…" : "Generate"}</button>
          </div>
        )}
        {error && <ErrorNote message={error} />}
      </Card>

      {report && <ReportView report={report} onPrintable={downloadPrintable} />}
      <VerifyReport />
    </>
  );
}

function ReportView({ report, onPrintable }: { report: Report; onPrintable: () => void }) {
  const r = report;
  const stopped = (r.requests.by_decision.block ?? 0) + (r.requests.by_decision.hold ?? 0);
  return (
    <Card
      title={`${r.ai_system.name}: ${r.from.slice(0, 10)} to ${r.to.slice(0, 10)}`}
      right={
        <div className="filters">
          <button className="ghost" onClick={() => save(new Blob([JSON.stringify(r, null, 2)], { type: "application/json" }), `report-${r.ai_system.name}-${r.from.slice(0, 10)}.json`)}>
            Download JSON
          </button>
          <button className="ghost" onClick={onPrintable}>Download printable</button>
        </div>
      }
    >
      <div className="stats">
        <Stat label="requests" value={num(r.requests.total)} />
        <Stat label="blocked or held" value={num(stopped)} tone={stopped > 0 ? "warn" : undefined} />
        <Stat label="requests with personal data redacted" value={num(r.personal_data.requests_with_redactions)} />
        <Stat label="human decisions logged" value={num(r.human_oversight.decisions_in_audit_log)} />
        <Stat label="audit chain" value={r.integrity.chain_ok ? "✓ intact" : "✗ broken"} tone={r.integrity.chain_ok ? "ok" : "bad"} />
      </div>

      <div className="grid2">
        <div>
          <h4>Decisions</h4>
          <ul className="plain">
            {Object.entries(r.requests.by_decision).map(([action, n]) => (
              <li key={action}><ActionBadge action={action} /> <b>{n}</b></li>
            ))}
          </ul>
          {r.requests.top_reasons && r.requests.top_reasons.length > 0 && (
            <>
              <h4>Most common reasons for stopping</h4>
              <ul className="plain">
                {r.requests.top_reasons.map((c) => <li key={c.name}><b>{c.count}×</b> {c.name}</li>)}
              </ul>
            </>
          )}
        </div>
        <div>
          <h4>Where the data went</h4>
          <ul className="plain">
            {(r.routing ?? []).map((x) => (
              <li key={x.model + x.provider}><span className="mono">{x.model}</span> via {x.provider} ({x.region}): <b>{x.requests}</b></li>
            ))}
            {(r.routing ?? []).length === 0 && <li className="muted">No requests reached a provider.</li>}
          </ul>
          <h4>Supports</h4>
          <ul className="plain small">
            {r.evidence.map((e) => <li key={e.regulation + e.article}><b>{e.regulation} {e.article}</b>: {e.topic}</li>)}
          </ul>
        </div>
      </div>

      <p className="seal">
        Sealed <span className="mono">sha256:{shortHash(r.hash)}</span> and recorded in the audit log.
      </p>
      <p className="muted small">{r.disclaimer}</p>
    </Card>
  );
}

// A saved report can be checked later: unchanged, and recorded in the
// audit log. The check runs on the gateway, not in the browser.
function VerifyReport() {
  const [result, setResult] = useState<{ intact: boolean; recorded: boolean } | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function check(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    e.target.value = ""; // allow choosing the same file again
    setResult(null);
    setError(null);
    if (!file) return;
    try {
      setResult(await api.verifyReport(await file.text()));
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }

  return (
    <Card title="Check a saved report">
      <p className="muted small">Choose a report you downloaded as JSON. The gateway checks it hasn't been changed and that it was recorded in the audit log.</p>
      <input type="file" accept="application/json,.json" onChange={check} aria-label="Report file" />
      {error && <ErrorNote message={error} />}
      {result && (
        <p className={result.intact && result.recorded ? "ok-note" : "error"} role="status">
          {result.intact && result.recorded && "✓ Unchanged, and recorded in the audit log."}
          {result.intact && !result.recorded && "✗ Unchanged, but not recorded in this gateway's audit log."}
          {!result.intact && "✗ This report has been changed since it was made."}
        </p>
      )}
    </Card>
  );
}

function save(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
