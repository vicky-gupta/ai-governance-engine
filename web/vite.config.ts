import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// The dashboard is served by the gateway itself, under /ui/ (see web/embed.go),
// so it calls the admin API on the same origin: no CORS, no second server.
//
// During development (npm run dev) Vite serves it on :5173 and forwards API
// calls to the gateway on :8080.
export default defineConfig({
  plugins: [react()],
  base: "/ui/",
  server: {
    port: 5173,
    proxy: {
      "/admin": "http://localhost:8080",
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    sourcemap: false,
  },
});
