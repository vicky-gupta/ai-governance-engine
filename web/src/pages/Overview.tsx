import { api } from "../api";
import { Card, ErrorNote, Loading, RiskBadge, Stat } from "../components/ui";
import { useLoad } from "../components/useLoad";
import { num, thisMonth } from "../format";

// Overview: what AI systems exist, how risky they are, whether the audit
// log is intact, and how much they were used this month.
export function Overview() {
  const systems = useLoad(api.systems);
  const chain = useLoad(api.verifyChain);
  const usage = useLoad(() => api.usage(thisMonth()));

  const highRisk = systems.data?.filter((s) => s.risk_tier === "high" || s.risk_tier === "unacceptable").length ?? 0;
  const requests = usage.data?.reduce((sum, r) => sum + r.requests, 0) ?? 0;
  const tokens = usage.data?.reduce((sum, r) => sum + r.total_tokens, 0) ?? 0;

  return (
    <>
      <div className="stats">
        <Stat label="AI systems registered" value={systems.data ? systems.data.length : "…"} />
        <Stat label="high or unacceptable risk" value={systems.data ? highRisk : "…"} tone={highRisk > 0 ? "warn" : "ok"} />
        <Stat label="requests this month" value={usage.data ? num(requests) : "…"} />
        <Stat label="tokens this month" value={usage.data ? num(tokens) : "…"} />
        <Stat
          label={chain.data ? `audit entries checked` : "audit log"}
          value={chain.loading ? "…" : chain.data?.ok ? `✓ ${num(chain.data.checked)}` : "✗ broken"}
          tone={chain.data ? (chain.data.ok ? "ok" : "bad") : undefined}
        />
      </div>

      {chain.data && !chain.data.ok && (
        <p className="error" role="alert">
          The audit log chain is broken at entry {chain.data.broken_at}: {chain.data.problem}. Entries from there on
          can't be trusted as evidence.
        </p>
      )}
      {chain.error && <ErrorNote message={`Audit check failed: ${chain.error}`} />}

      <Card title="AI systems" right={<button className="ghost" onClick={systems.reload}>Refresh</button>}>
        {systems.loading && <Loading />}
        {systems.error && <ErrorNote message={systems.error} />}
        {systems.data && (
          <table>
            <thead>
              <tr>
                <th>Name</th>
                <th>Owner</th>
                <th>Purpose</th>
                <th>Risk</th>
                <th>Status</th>
                <th className="n">Rate limit</th>
                <th className="n">Token budget</th>
              </tr>
            </thead>
            <tbody>
              {systems.data.map((s) => (
                <tr key={s.id}>
                  <td className="strong">{s.name}</td>
                  <td>{s.owner}</td>
                  <td className="muted">{s.purpose}</td>
                  <td><RiskBadge tier={s.risk_tier} /></td>
                  <td>{s.status}</td>
                  <td className="n">{s.rate_limit_rpm ? `${s.rate_limit_rpm}/min` : "default"}</td>
                  <td className="n">{s.monthly_token_budget ? num(s.monthly_token_budget) : "none"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
    </>
  );
}
