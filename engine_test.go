package pdfengine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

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
