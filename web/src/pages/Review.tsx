import { useEffect, useState } from "react";
import { ApiError, api } from "../api";
import { Card, ErrorNote, Loading } from "../components/ui";
import { useLoad } from "../components/useLoad";
import { dateTime, shortHash } from "../format";
import type { Approval, ApprovalStatus } from "../types";

// The reviewer's screen: requests and tool calls the gateway held for a
// human decision (EU AI Act Art. 14, GDPR Art. 22). The reviewer sees the
// content as the gateway stored it, with personal data already replaced
// by tokens like [EMAIL_1], and decides on exactly that content.
export function Review() {
  const [status, setStatus] = useState<ApprovalStatus>("pending");
  const [openID, setOpenID] = useState<string | null>(null);
  const queue = useLoad(() => api.queue(status), [status]);

  // New held requests arrive while the page is open: check every 30 s.
  useEffect(() => {
    if (status !== "pending" || openID) return;
    const t = setInterval(queue.reload, 30_000);
    return () => clearInterval(t);
  }, [status, openID, queue.reload]);

  if (openID) {
    return (
      <Decision
        id={openID}
        onDone={() => {
          setOpenID(null);
          queue.reload();
        }}
      />
    );
  }

  return (
    <Card
      title={status === "pending" ? "Waiting for a decision" : `${status[0].toUpperCase()}${status.slice(1)}`}
      right={
        <div className="filters">
          <div className="segmented" role="tablist" aria-label="Status">
            {(["pending", "approved", "rejected", "used"] as ApprovalStatus[]).map((s) => (
              <button key={s} type="button" role="tab" aria-selected={s === status} className={s === status ? "on" : ""} onClick={() => setStatus(s)}>
                {s}
              </button>
            ))}
          </div>
          <button className="ghost" onClick={queue.reload}>Refresh</button>
        </div>
      }
    >
      {queue.loading && !queue.data && <Loading />}
      {queue.error && <ErrorNote message={queue.error} />}
      {queue.data && queue.data.length === 0 && (
        <p className="muted">{status === "pending" ? "Nothing is waiting for you." : `No ${status} approvals.`}</p>
      )}
      {queue.data && queue.data.length > 0 && (
        <table className="clickable">
          <thead>
            <tr>
              <th>Held at</th>
              <th>AI system</th>
              <th>What</th>
              <th>{status === "pending" ? "Expires" : "Decided by"}</th>
              <th>Request</th>
            </tr>
          </thead>
          <tbody>
            {queue.data.map((a) => (
              <tr key={a.id} onClick={() => setOpenID(a.id)}>
                <td className="nowrap">{dateTime(a.created_at)}</td>
                <td className="strong">{a.ai_system || "–"}</td>
                <td><KindBadge kind={a.kind} /></td>
                <td className="nowrap">{status === "pending" ? timeLeft(a.expires_at) : a.decided_by || "–"}</td>
                <td className="mono">{a.request_id}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Card>
  );
}

function Decision({ id, onDone }: { id: string; onDone: () => void }) {
  const item = useLoad(() => api.approval(id), [id]);
  const [note, setNote] = useState("");
  const [checked, setChecked] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState<Approval | null>(null);

  async function decide(approve: boolean) {
    if (!item.data) return;
    setBusy(true);
    setError(null);
    try {
      setDone(await api.decide(id, approve, item.data.approval.content_hash, note.trim()));
    } catch (e) {
      // 409: decided by someone else, expired, or the content changed
      // since it was shown. Reload so the reviewer sees the current state.
      setError(e instanceof Error ? e.message : String(e));
      if (e instanceof ApiError && e.status === 409) item.reload();
    } finally {
      setBusy(false);
    }
  }

  const back = <button className="ghost" onClick={onDone}>← Back to the list</button>;
  if (item.loading && !item.data) return <Card title="Loading…" right={back}><Loading /></Card>;
  if (item.error || !item.data) return <Card title="Approval" right={back}><ErrorNote message={item.error ?? "not found"} /></Card>;

  const { approval: a, content: c } = item.data;
  const open = a.status === "pending" && !a.expired;

  return (
    <Card title={`${c.ai_system}: ${a.kind === "tool_calls" ? "tool call" : "request"} held for review`} right={back}>
      <dl className="facts">
        <dt>Held because</dt><dd className="strong">{c.held_because}</dd>
        <dt>Model</dt><dd className="mono">{c.model}</dd>
        <dt>Held at</dt><dd>{dateTime(a.created_at)}</dd>
        <dt>Status</dt>
        <dd>
          <span className={`badge status-${a.expired ? "expired" : a.status}`}>{a.expired ? "expired" : a.status}</span>
          {open && <span className="muted"> · expires {timeLeft(a.expires_at)}</span>}
          {a.decided_by && <span className="muted"> · by {a.decided_by}, {dateTime(a.decided_at!)}</span>}
        </dd>
        <dt>Request ID</dt><dd className="mono" data-request-id={a.request_id}>{a.request_id}</dd>
        <dt>Content hash</dt><dd className="mono" title={a.content_hash}>sha256:{shortHash(a.content_hash)}</dd>
      </dl>

      <h4>{a.kind === "tool_calls" ? "The conversation" : "The request"}</h4>
      <div className="messages">
        {c.messages.map((m, i) => (
          <div key={i} className={`msg msg-${m.role}`}>
            <div className="msg-role">{m.role}</div>
            <div className="msg-text"><Redacted text={m.text} /></div>
          </div>
        ))}
      </div>

      {c.tool_calls && c.tool_calls.length > 0 && (
        <>
          <h4>What the model wants to do</h4>
          {c.tool_calls.map((t, i) => (
            <div key={i} className="toolcall">
              <div className="mono strong">{t.name}</div>
              <pre className="mono">{pretty(t.arguments)}</pre>
            </div>
          ))}
          <p className="muted small">If you approve, the AI system gets exactly this answer. The model is not asked again.</p>
        </>
      )}

      {done ? (
        <p className={done.status === "approved" ? "ok-note" : "error"} role="status">
          {done.status === "approved" ? "✓ Approved." : "✗ Rejected."} Your decision is in the audit log under your name.{" "}
          <button className="ghost" onClick={onDone}>Back to the list</button>
        </p>
      ) : open ? (
        <div className="decide">
          <label htmlFor="note">Note (optional, stays with this approval, not in the audit log)</label>
          <textarea id="note" rows={3} maxLength={2000} value={note} onChange={(e) => setNote(e.target.value)} placeholder="Why you decided this way. No personal data, please." />
          <label className="check">
            <input type="checkbox" checked={checked} onChange={(e) => setChecked(e.target.checked)} />
            I have read the content above and decide on it.
          </label>
          {error && <ErrorNote message={error} />}
          <div className="filters">
            <button className="approve" disabled={!checked || busy} onClick={() => decide(true)}>Approve</button>
            <button className="reject" disabled={!checked || busy} onClick={() => decide(false)}>Reject</button>
          </div>
        </div>
      ) : (
        <>
          {error && <ErrorNote message={error} />}
          <p className="muted">This approval can't be decided any more{a.expired ? ": it expired." : "."}</p>
          {a.note && <p><span className="muted">Note:</span> {a.note}</p>}
        </>
      )}
    </Card>
  );
}

function KindBadge({ kind }: { kind: Approval["kind"] }) {
  return <span className={`badge kind-${kind}`}>{kind === "tool_calls" ? "tool call" : "request"}</span>;
}

// Shows redaction tokens like [EMAIL_1] highlighted, so the reviewer sees
// at a glance where personal data was removed.
function Redacted({ text }: { text: string }) {
  const parts = text.split(/(\[[A-Z]+(?:_[A-Z]+)*_\d+\])/g);
  return <>{parts.map((p, i) => (i % 2 === 1 ? <mark key={i}>{p}</mark> : p))}</>;
}

function pretty(args: string): string {
  try {
    return JSON.stringify(JSON.parse(args), null, 2);
  } catch {
    return args; // not valid JSON: show it exactly as the model wrote it
  }
}

function timeLeft(iso: string): string {
  const ms = new Date(iso).getTime() - Date.now();
  if (ms <= 0) return "now";
  const h = Math.floor(ms / 3_600_000);
  const m = Math.floor((ms % 3_600_000) / 60_000);
  return h > 0 ? `in ${h} h ${m} min` : `in ${m} min`;
}
