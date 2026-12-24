package pdfengine

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestScale(t *testing.T) {
	for scale, want := range map[float64]string{0: `--scale:1.5"`, 1: `--scale:1"`} {
		w := httptest.NewRecorder()
		New(Config{Scale: scale, CacheDir: t.TempDir()}).Handler("/pdf").ServeHTTP(w, httptest.NewRequest("GET", "/pdf/view/x", nil))
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("scale %g: missing %s", scale, want)
		}
	}
	if New(Config{Router: gin.New(), Scale: 9, CacheDir: t.TempDir()}).Init() == nil {
		t.Error("a wrong Scale gives no error")
	}
}
