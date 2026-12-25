package pdfengine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type fakeRenderer struct{}

func (fakeRenderer) Info(context.Context, string) ([]PageSize, error) { return nil, nil }
func (fakeRenderer) Page(context.Context, string, int, string) error  { return nil }

func TestInitMountsRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	blocked := func(c *gin.Context) { c.AbortWithStatus(http.StatusUnauthorized) }
	e := New(Config{Router: r, Prefix: "/books", Renderer: fakeRenderer{}, CacheDir: t.TempDir(), Middleware: []gin.HandlerFunc{blocked}})
	if err := e.Init(); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/books/viewer.css", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("middleware not applied: %d", w.Code)
	}

	r = gin.New()
	if err := New(Config{Router: r, Renderer: fakeRenderer{}, CacheDir: t.TempDir()}).Init(); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/pdf/viewer.css", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("/pdf/viewer.css = %d", w.Code)
	}
}

func TestSources(t *testing.T) {
	dir := t.TempDir()
	file := dir + "/my book.pdf"
	if err := os.WriteFile(file, []byte("%PDF"), 0o600); err != nil {
		t.Fatal(err)
	}
	src := Sources{Files{"book": file}, DirSource(dir)}
	if got, err := src.Path(context.Background(), "book"); err != nil || got != file {
		t.Fatalf("Files: %q %v", got, err)
	}
	if _, err := src.Path(context.Background(), "missing"); err != ErrNotFound {
		t.Fatalf("missing: %v", err)
	}
}

type onePage struct{}

func (onePage) Info(context.Context, string) ([]PageSize, error) {
	return []PageSize{{W: 1, H: 1}}, nil
}
func (onePage) Page(_ context.Context, _ string, _ int, out string) error {
	return os.WriteFile(out, []byte("<svg/>"), 0o600)
}

func TestGroupAndCache(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/a.pdf", []byte("%PDF"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	signedIn := true
	auth := func(c *gin.Context) {
		if !signedIn {
			c.AbortWithStatus(http.StatusUnauthorized)
		}
	}
	if err := New(Config{Router: r.Group("/v1"), Source: DirSource(dir), Renderer: onePage{}, CacheDir: t.TempDir(), Middleware: []gin.HandlerFunc{auth}}).Init(); err != nil {
		t.Fatal(err)
	}
	get := func(tag string) *httptest.ResponseRecorder {
		w, q := httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/pdf/docs/a/pages/1", nil)
		q.Header.Set("If-None-Match", tag)
		r.ServeHTTP(w, q)
		return w
	}
	first := get("")
	tag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || first.Body.String() != "<svg/>" || tag == "" || first.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatal(first.Code, first.Header(), first.Body)
	}
	if again := get(tag); again.Code != http.StatusNotModified || again.Body.Len() != 0 {
		t.Fatal("same page", again.Code)
	}
	signedIn = false
	if w := get(tag); w.Code != http.StatusUnauthorized {
		t.Fatal("after sign-out", w.Code)
	}
}

func TestCacheSize(t *testing.T) {
	dir, cache := t.TempDir(), t.TempDir()
	names := []string{"a", "b", "c", "d", "e", "f"}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name+".pdf"), []byte("%PDF"+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mine := filepath.Join(cache, "mine.txt")
	if err := os.WriteFile(mine, []byte("not a page"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := New(Config{Source: DirSource(dir), Renderer: onePage{}, CacheDir: cache, CacheSize: 100})
	if err := e.Init(); err != nil {
		t.Fatal(err)
	}
	page := func(name string) string {
		t.Helper()
		file, key, err := e.open(t.Context(), name)
		if err != nil {
			t.Fatal(err)
		}
		out, err := e.render(t.Context(), file, key, 1)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(out); err != nil {
			t.Fatal("the new page is gone: ", err)
		}
		time.Sleep(5 * time.Millisecond)
		return out
	}
	first := page("a")
	for _, name := range names[1:] {
		page(name)
		page("a") // opened all the time, so it stays
	}
	if _, err := os.Stat(first); err != nil {
		t.Error("a page in use was deleted")
	}
	if _, err := os.Stat(mine); err != nil {
		t.Error("deleted a file that is not a page")
	}
	if files, _ := filepath.Glob(cache + "/*.svgz"); len(files) < 2 || len(files) >= len(names) || e.used.Load() > 100 {
		t.Error("cache: ", len(files), " files, ", e.used.Load(), " bytes")
	}
}
