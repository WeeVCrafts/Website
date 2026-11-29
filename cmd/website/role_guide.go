package main

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed roleguide/*
var roleGuideAssets embed.FS

func registerRoleGuide(mux *http.ServeMux) {
	assets, err := fs.Sub(roleGuideAssets, "roleguide")
	if err != nil {
		panic(err)
	}
	for _, path := range []string{"/srsfile.html", "/srsfile.css", "/srsfile.js"} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			if path == "/srsfile.html" {
				w.Header().Set("X-Robots-Tag", "noindex, follow")
				w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; form-action 'none'; frame-ancestors 'self'; base-uri 'none'")
			}
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, assets, path[1:])
		})
	}
}
