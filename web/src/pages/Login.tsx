import { useState, type FormEvent } from "react";
import { checkToken, setToken } from "../api";

// The sign-in screen asks for the gateway's admin token (ADMIN_TOKEN). It
// is checked against the API before it is kept, and kept only for this tab.
export function Login({ onSignedIn }: { onSignedIn: () => void }) {
  const [token, setValue] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await checkToken(token.trim());
      setToken(token.trim());
      onSignedIn();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="login">
      <form onSubmit={submit} className="card login-card">
        <p className="kicker">AI GOVERNANCE GATEWAY</p>
        <h1>Compliance dashboard</h1>
        <label htmlFor="token">Admin token</label>
        <input
          id="token"
          type="password"
          autoComplete="off"
          value={token}
          onChange={(e) => setValue(e.target.value)}
          placeholder="ADMIN_TOKEN"
          autoFocus
        />
        {error && <p className="error" role="alert">{error}</p>}
        <button type="submit" disabled={busy || token.trim() === ""}>
          {busy ? "Checking…" : "Sign in"}
        </button>
        <p className="muted small">Kept for this browser tab only. Closing the tab signs you out.</p>
      </form>
    </main>
  );
}
