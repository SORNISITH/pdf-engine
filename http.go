package pdfengine

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
)

//go:embed web
var web embed.FS

// Handler [Public]: serves the viewer and API without Gin.
func (e *Engine) Handler(prefix string) http.Handler {
	mux := http.NewServeMux()
	asset := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, web, "web/"+name) }
	}
	mux.HandleFunc("GET /view/{id}", func(w http.ResponseWriter, _ *http.Request) {
		page, err := web.ReadFile("web/viewer.html")
		if err != nil {
			e.fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(bytes.Replace(page, []byte("{{SCALE}}"), strconv.AppendFloat(nil, e.cfg.Scale, 'g', -1, 64), 1))
	})
	mux.HandleFunc("GET /viewer.js", asset("viewer.js"))
	mux.HandleFunc("GET /viewer.css", asset("viewer.css"))
	mux.HandleFunc("GET /docs/{id}", e.serveInfo)
	mux.HandleFunc("GET /docs/{id}/pages/{n}", e.servePage)
	return http.StripPrefix(strings.TrimRight(prefix, "/"), mux)
}

// serveInfo [Route]: GET /pdf/docs/:id
func (e *Engine) serveInfo(w http.ResponseWriter, r *http.Request) {
	file, key, err := e.open(r.Context(), r.PathValue("id"))
	if err != nil {
		e.fail(w, err)
		return
	}
	pages, err := e.pages(r.Context(), file, key)
	if err != nil {
		e.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"version": key, "pages": pages})
}

// servePage [Route]: GET /pdf/docs/:id/pages/:n
func (e *Engine) servePage(w http.ResponseWriter, r *http.Request) {
	file, key, err := e.open(r.Context(), r.PathValue("id"))
	if err != nil {
		e.fail(w, err)
		return
	}
	pages, err := e.pages(r.Context(), file, key)
	if err != nil {
		e.fail(w, err)
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 || n > len(pages) {
		e.fail(w, ErrNotFound)
		return
	}
	// The browser asks every time, so access is checked again after sign-out.
	w.Header().Set("Cache-Control", "private, no-cache")
	tag := `W/"` + key + "-" + strconv.Itoa(n) + `"`
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	path, err := e.render(r.Context(), file, key, n)
	if err != nil {
		e.fail(w, err)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		e.fail(w, err)
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", "image/svg+xml")
	h.Set("ETag", tag)
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:")
	h.Set("Vary", "Accept-Encoding")
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		_, _ = io.Copy(w, f)
		return
	}
	z, err := gzip.NewReader(f)
	if err != nil {
		e.fail(w, err)
		return
	}
	_, _ = io.Copy(w, z)
}

// fail [Private]: writes the HTTP error and logs details.
func (e *Engine) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	e.cfg.Logger.Error("pdf-engine: could not render document", "error", err)
	http.Error(w, "could not render document", http.StatusInternalServerError)
}
