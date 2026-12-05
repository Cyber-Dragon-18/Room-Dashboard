package main

// spa.go — serves the built Svelte app (web/build) from the Go server.
//
// The app is a single-page app: there is no real "room.html". So:
//   - a file that exists (/_app/start.js, /favicon.png) → serve that file
//   - anything else (/room, /planner)                    → serve index.html,
//     and the Svelte router shows the right page

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func spaHandler(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	index := filepath.Join(dir, "index.html")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Unknown API routes stay real 404s, never the HTML page
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}

		// filepath.Clean removes tricks like "/../../etc/passwd"
		path := filepath.Join(dir, filepath.Clean("/"+r.URL.Path))

		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			// Built JS/CSS have a hash in their name, so they can be cached forever
			switch {
			case strings.HasPrefix(r.URL.Path, "/_app/immutable/"):
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			case strings.HasPrefix(r.URL.Path, "/models/"):
				// Jarvis's speech model: big and rarely changes → cache for 30 days
				w.Header().Set("Cache-Control", "public, max-age=2592000")
			case r.URL.Path == "/service-worker.js" || r.URL.Path == "/manifest.webmanifest":
				// Always check for a new version, or the tablet could run an old app for days
				w.Header().Set("Cache-Control", "no-cache")
			}
			files.ServeHTTP(w, r)
			return
		}

		// Not a file → it's a page of the app. Never cache index.html,
		// so a new deploy is picked up on the next reload.
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, index)
	})
}
