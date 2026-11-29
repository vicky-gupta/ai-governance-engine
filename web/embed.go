// Package web serves the compliance dashboard (the React app in this
// folder) from inside the gateway binary, under /ui/.
//
// npm run build writes the app to dist/, and go:embed packs dist/ into
// the binary at compile time. Without a build, dist/ holds only .gitkeep
// and /ui/ says how to build it.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:dist
var dist embed.FS

// The page talks only to this gateway: no scripts, styles, fonts or
// connections from anywhere else, and it can't be framed (clickjacking).
// It holds the admin token, so this is what keeps injected or third-party
// code from reading it.
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
	"connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// Handler serves the dashboard. Mount it at /ui/.
func Handler() http.Handler {
	files, _ := fs.Sub(dist, "dist") // can't fail: dist is embedded
	built := exists(files, "index.html")
	fileServer := http.StripPrefix("/ui/", http.FileServerFS(files))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")

		if !built {
			http.Error(w, "dashboard not built: run `npm ci` and `npm run build` in web/, then rebuild the gateway",
				http.StatusServiceUnavailable)
			return
		}
		// Built files have a content hash in their name, so they never
		// change and can be cached for good. index.html must always be
		// fresh, or a browser keeps loading an old build.
		if strings.HasPrefix(r.URL.Path, "/ui/assets/") {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			h.Set("Cache-Control", "no-cache")
		}
		fileServer.ServeHTTP(w, r)
	})
}

func exists(files fs.FS, name string) bool {
	_, err := fs.Stat(files, name)
	return err == nil
}
