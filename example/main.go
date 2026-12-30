// Demo of pdf-engine: go run ./example, then open http://127.0.0.1:7274
package main

import (
	"context"
	_ "embed"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"

	pdfengine "github.com/SORNISITH/pdf-engine"
	themeui "github.com/SORNISITH/theme-ui"
	"github.com/gin-gonic/gin"
)

//go:embed index.html
var pageText string

var page = template.Must(template.New("page").Parse(pageText))

// demoRenderer [Private]: draws a simple sample page instead of running Poppler.
type demoRenderer struct{}

// Info [Private]: two sample pages.
func (demoRenderer) Info(context.Context, string) ([]pdfengine.PageSize, error) {
	return []pdfengine.PageSize{{W: 600, H: 800}, {W: 600, H: 800}}, nil
}

// Page [Private]: writes one sample SVG page.
func (demoRenderer) Page(_ context.Context, _ string, n int, out string) error {
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="600" height="800" viewBox="0 0 600 800">
<rect width="600" height="800" fill="#ffffff"/>
<rect x="0" y="0" width="600" height="90" fill="#1f5fa8"/>
<text x="40" y="58" font-family="sans-serif" font-size="30" fill="#ffffff">Demo PDF page %d</text>
<rect x="40" y="130" width="520" height="12" rx="6" fill="#d9e3f0"/>
<rect x="40" y="170" width="480" height="12" rx="6" fill="#d9e3f0"/>
<rect x="40" y="210" width="500" height="12" rx="6" fill="#d9e3f0"/>
<rect x="40" y="280" width="240" height="160" rx="10" fill="#1f5fa8" opacity="0.15"/>
<text x="60" y="380" font-family="sans-serif" font-size="22" fill="#1f5fa8">Sample content</text>
<text x="40" y="760" font-family="sans-serif" font-size="16" fill="#636363">Rendered in memory by the pdf-engine example</text>
</svg>`, n)
	return os.WriteFile(out, []byte(svg), 0o600)
}

// check [Private]: stops the demo on a setup error.
func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	dir, err := os.MkdirTemp("", "pdf-engine-example-")
	check(err)
	defer os.RemoveAll(dir)
	pdfPath := filepath.Join(dir, "demo.pdf")
	check(os.WriteFile(pdfPath, []byte("%PDF-1.4\n% sample file for the pdf-engine example\n"), 0o600))
	r := gin.Default()
	check(themeui.New(themeui.Config{Router: r, Pick: func(c *gin.Context) themeui.Theme {
		name, _ := c.Cookie("theme")
		theme, _ := themeui.Find(name)
		return theme
	}}).Init())
	engine := pdfengine.New(pdfengine.Config{
		Router:   r,
		Prefix:   "/pdf",
		Source:   pdfengine.Files{"demo": pdfPath},
		Renderer: demoRenderer{},
		CacheDir: filepath.Join(dir, "cache"),
	})
	check(engine.Init())
	r.GET("/", func(c *gin.Context) {
		if name, set := c.GetQuery("theme"); set {
			if theme, ok := themeui.Find(name); ok {
				c.SetCookie("theme", theme.Name, 0, "/", "", false, true)
			} else {
				c.SetCookie("theme", "", -1, "/", "", false, true)
			}
			c.Redirect(http.StatusSeeOther, "/")
			return
		}
		name, _ := c.Cookie("theme")
		theme, _ := themeui.Find(name)
		c.Header("Content-Type", "text/html; charset=utf-8")
		if err := page.Execute(c.Writer, gin.H{"Themes": themeui.Themes, "Theme": theme}); err != nil {
			log.Print(err)
		}
	})
	check(r.Run("127.0.0.1:7274"))
}
