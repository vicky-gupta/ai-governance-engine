// Where the page finds its server and its human check.
// Phase 6: replace the two YOUR-... values with your real ones.
const local = ["localhost", "127.0.0.1"].includes(location.hostname);

export const config = {
  // The playground API (Phase 2). Locally it runs on port 8090.
  apiUrl: local ? "http://localhost:8090" : "https://YOUR-NAME.duckdns.org",

  // Cloudflare Turnstile site key (public). Locally: Cloudflare's test key,
  // which always passes.
  turnstileSiteKey: local ? "1x00000000000000000000AA" : "YOUR-TURNSTILE-SITE-KEY",
};
