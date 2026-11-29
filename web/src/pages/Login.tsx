import { useState, type FormEvent } from "react";
import { checkToken, setToken, type Role } from "../api";

// The sign-in screen. Compliance staff sign in with the gateway's admin
// token, reviewers with their own reviewer token. Either is checked
// against the API before it is kept, and kept only for this tab.
export function Login({ onSignedIn }: { onSignedIn: (role: Role) => void }) {
  const [role, setRole] = useState<Role>("admin");
  const [token, setValue] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await checkToken(token.trim(), role);
      setToken(token.trim(), role);
      onSignedIn(role);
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
        <h1>Sign in</h1>
        <div className="segmented" role="radiogroup" aria-label="Sign in as">
          <button type="button" role="radio" aria-checked={role === "admin"} className={role === "admin" ? "on" : ""} onClick={() => setRole("admin")}>
            Compliance
          </button>
          <button type="button" role="radio" aria-checked={role === "reviewer"} className={role === "reviewer" ? "on" : ""} onClick={() => setRole("reviewer")}>
            Reviewer
          </button>
        </div>
        <label htmlFor="token">{role === "admin" ? "Admin token" : "Your reviewer token"}</label>
        <input
          id="token"
          type="password"
          autoComplete="off"
          value={token}
          onChange={(e) => setValue(e.target.value)}
          placeholder={role === "admin" ? "ADMIN_TOKEN" : "aigovr_…"}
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
