import { useEffect, useState } from "react";
import { getToken, setToken, whenUnauthorized } from "./api";
import { AuditLog } from "./pages/AuditLog";
import { Login } from "./pages/Login";
import { Overview } from "./pages/Overview";
import { Reports } from "./pages/Reports";
import { Usage } from "./pages/Usage";

// Pages are picked by the URL hash (#/audit), so links and the back button
// work without a router library, and the gateway only serves one file.
const pages = {
  overview: { title: "Overview", component: Overview },
  audit: { title: "Audit log", component: AuditLog },
  usage: { title: "Usage", component: Usage },
  reports: { title: "Reports", component: Reports },
} as const;
type PageKey = keyof typeof pages;

function currentPage(): PageKey {
  const key = window.location.hash.replace(/^#\/?/, "");
  return key in pages ? (key as PageKey) : "overview";
}

export function App() {
  const [signedIn, setSignedIn] = useState(getToken() !== null);
  const [page, setPage] = useState<PageKey>(currentPage());

  useEffect(() => {
    const onHash = () => setPage(currentPage());
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);

  useEffect(() => {
    // A 401 anywhere means the token was changed or revoked: sign out.
    whenUnauthorized(() => {
      setToken(null);
      setSignedIn(false);
    });
  }, []);

  if (!signedIn) return <Login onSignedIn={() => setSignedIn(true)} />;

  const Page = pages[page].component;
  return (
    <div className="shell">
      <nav className="side">
        <div className="brand">
          <span className="dot" /> AI Governance
        </div>
        {(Object.keys(pages) as PageKey[]).map((key) => (
          <a key={key} href={`#/${key}`} className={key === page ? "active" : ""} aria-current={key === page ? "page" : undefined}>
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
        <h1>{pages[page].title}</h1>
        <Page />
      </main>
    </div>
  );
}
