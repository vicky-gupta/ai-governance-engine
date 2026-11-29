import { useEffect, useState, type ComponentType } from "react";
import { getRole, getToken, setToken, whenUnauthorized, type Role } from "./api";
import { AuditLog } from "./pages/AuditLog";
import { Login } from "./pages/Login";
import { Overview } from "./pages/Overview";
import { Reports } from "./pages/Reports";
import { Review } from "./pages/Review";
import { Usage } from "./pages/Usage";

// Pages are picked by the URL hash (#/audit), so links and the back button
// work without a router library, and the gateway only serves one file.
// Each role gets its own pages: the API would refuse the others anyway.
type Page = { title: string; component: ComponentType };
const pagesFor: Record<Role, Record<string, Page>> = {
  admin: {
    overview: { title: "Overview", component: Overview },
    audit: { title: "Audit log", component: AuditLog },
    usage: { title: "Usage", component: Usage },
    reports: { title: "Reports", component: Reports },
  },
  reviewer: {
    review: { title: "Review", component: Review },
  },
};

function currentPage(role: Role): string {
  const key = window.location.hash.replace(/^#\/?/, "");
  const pages = pagesFor[role];
  return key in pages ? key : Object.keys(pages)[0];
}

export function App() {
  const [signedIn, setSignedIn] = useState(getToken() !== null);
  const [role, setRole] = useState<Role>(getRole());
  const [page, setPage] = useState(currentPage(role));

  useEffect(() => {
    const onHash = () => setPage(currentPage(role));
    window.addEventListener("hashchange", onHash);
    onHash();
    return () => window.removeEventListener("hashchange", onHash);
  }, [role]);

  useEffect(() => {
    // A 401 anywhere means the token was changed or revoked: sign out.
    whenUnauthorized(() => {
      setToken(null);
      setSignedIn(false);
    });
  }, []);

  if (!signedIn) {
    return (
      <Login
        onSignedIn={(r) => {
          setRole(r);
          setSignedIn(true);
        }}
      />
    );
  }

  const pages = pagesFor[role];
  const current = page in pages ? page : Object.keys(pages)[0]; // right after a role change
  const Page = pages[current].component;
  return (
    <div className="shell">
      <nav className="side">
        <div className="brand">
          <span className="dot" /> AI Governance
        </div>
        <div className="role">{role === "admin" ? "Compliance" : "Reviewer"}</div>
        {Object.keys(pages).map((key) => (
          <a key={key} href={`#/${key}`} className={key === current ? "active" : ""} aria-current={key === current ? "page" : undefined}>
            {pages[key].title}
          </a>
        ))}
        <button
          className="ghost signout"
          onClick={() => {
            setToken(null);
            setSignedIn(false);
          }}
        >
          Sign out
        </button>
      </nav>
      <main className="content">
        <h1>{pages[current].title}</h1>
        <Page />
      </main>
    </div>
  );
}
