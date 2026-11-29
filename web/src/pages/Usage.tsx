import { useState } from "react";
import { api } from "../api";
import { Card, ErrorNote, Loading } from "../components/ui";
import { useLoad } from "../components/useLoad";
import { num, thisMonth } from "../format";

// Token use per AI system for one month, against its budget (Module 8B).
export function Usage() {
  const [month, setMonth] = useState(thisMonth());
  const usage = useLoad(() => api.usage(month), [month]);

  return (
    <Card
      title="Tokens per AI system"
      right={<input type="month" aria-label="Month" value={month} max={thisMonth()} onChange={(e) => e.target.value && setMonth(e.target.value)} />}
    >
      {usage.loading && <Loading />}
      {usage.error && <ErrorNote message={usage.error} />}
      {usage.data && usage.data.length === 0 && <p className="muted">No usage recorded in {month}.</p>}
      {usage.data && usage.data.length > 0 && (
        <table>
          <thead>
            <tr>
              <th>AI system</th>
              <th className="n">Requests</th>
              <th className="n">Prompt tokens</th>
              <th className="n">Completion tokens</th>
              <th className="n">Total</th>
              <th>Monthly budget</th>
            </tr>
          </thead>
          <tbody>
            {usage.data.map((r) => {
              const share = r.monthly_token_budget ? r.total_tokens / r.monthly_token_budget : null;
              return (
                <tr key={r.ai_system_id}>
                  <td className="strong">{r.ai_system_name}</td>
                  <td className="n">{num(r.requests)}</td>
                  <td className="n">{num(r.prompt_tokens)}</td>
                  <td className="n">{num(r.completion_tokens)}</td>
                  <td className="n strong">{num(r.total_tokens)}</td>
                  <td>
                    {share == null ? (
                      <span className="muted">no budget</span>
                    ) : (
                      <div className="budget">
                        <div className="budget-bar">
                          <i className={share >= 1 ? "over" : share >= 0.8 ? "near" : ""} style={{ width: `${Math.min(share, 1) * 100}%` }} />
                        </div>
                        <span>{Math.round(share * 100)}% of {num(r.monthly_token_budget)}</span>
                      </div>
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}
    </Card>
  );
}
