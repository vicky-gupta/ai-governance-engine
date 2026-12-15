// Where the page finds its server and its human check.
const local = ["localhost", "127.0.0.1"].includes(location.hostname);

export const config = {
  // The playground API (Phase 2). Locally it runs on port 8090.
  apiUrl: local ? "http://localhost:8090" : "https://ai-governance.duckdns.org",

  // Cloudflare Turnstile site key. It's public (every visitor's browser
  // sees it), so it's safe to commit; the SECRET key stays on the server.
  // Locally: Cloudflare's test key, which always passes.
  turnstileSiteKey: local ? "1x00000000000000000000AA" : "0x4AAAAAAGnkQroFBXcu81rb",
};
