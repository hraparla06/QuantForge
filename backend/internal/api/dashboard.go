package api

import (
	"net/http"
	"path/filepath"
)

func Dashboard(next http.Handler, assets, reports string) http.Handler {
	mux := http.NewServeMux()
	for route, file := range map[string]string{"/{$}": "index.html", "/dashboard.js": "dashboard.js", "/dashboard.css": "dashboard.css"} {
		mux.HandleFunc("GET "+route, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, filepath.Join(assets, file))
		})
	}
	mux.HandleFunc("GET /dashboard-data.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, filepath.Join(reports, "dashboard-data.json"))
	})
	mux.Handle("/", next)
	return mux
}
