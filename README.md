# pdf-engine: PDF viewer for Go

**[Example](https://sornisith.github.io/example/pdf-engine)**

Shows PDF files in the browser, page by page, with zoom and page links. Pages are turned into SVG on the server with Poppler and cached, so the PDF file itself is never sent.

![pdf-engine](screenshot.png)

## Configuration

```go
pdf := pdfengine.New(pdfengine.Config{
	Router:     router,
	Middleware: []gin.HandlerFunc{auth.RequireAuth()},
	CacheDir:   "./data/pdfcache",
})
if err := pdf.Init(); err != nil {
	log.Fatal(err)
}
```

No gin:

```go
http.Handle("/pdf/", pdf.Handler("/pdf"))
```

### `pdfengine.Config`

| Field | Type | Default / Notes |
| --- | --- | --- |
| `Router` | `gin.IRouter` | set -> mounts routes |
| `Prefix` | `string` | `"/pdf"` |
| `Scale` | `float64` | `1.5`; `1` = normal size, `0.5` to `3`; phones always `1` |
| `Middleware` | `[]gin.HandlerFunc` | e.g. `auth.RequireAuth()` |
| `Source` | `Source` | `DirSource("./pdfs")` -> `<dir>/<id>.pdf` |
|  |  | `Files{"go": "./guide.pdf"}` -> id to path |
|  |  | `Sources{Files{...}, DirSource("./pdfs")}` -> first match |
| `Renderer` | `Renderer` | `Poppler{}` |
| `CacheDir` | `string` | `"./.pdfcache"` |
| `CacheSize` | `int64` | `1 << 30` (1 GB); pages nobody opened for the longest time are deleted first |
| `Workers` | `int` | `2` |
| `Timeout` | `time.Duration` | `20s` |
| `Logger` | `*slog.Logger` | `slog.Default()` |

## Custom

```go
pdfengine.Config{Router: router, Source: pdfengine.Sources{
	pdfengine.Files{"go": "./guide.pdf"}, // /pdf/view/go
	pdfengine.DirSource("./pdfs"),                         // /pdf/view/<id>
}}
```

```go
type S3Source struct{}
func (S3Source) Path(ctx context.Context, id string) (string, error) { /* download, return local path */ }

type MuPDF struct{}
func (MuPDF) Info(ctx context.Context, file string) ([]pdfengine.PageSize, error) { ... }
func (MuPDF) Page(ctx context.Context, file string, page int, out string) error  { ... }

pdfengine.New(pdfengine.Config{Router: router, Source: S3Source{}, Renderer: MuPDF{}})
```

## Theme

Colors, font, gap, corners, borders and shadows come from [theme-ui](https://github.com/SORNISITH/theme-ui). Without it: the default look, light or dark.

```go
themeui.New(themeui.Config{Router: router, Theme: themeui.Nord}).Init() // all UI modules
themeui.Config{Pages: map[string]themeui.Theme{"/pdf": themeui.Dracula}} // only the viewer
```

## API

- `pdfengine.New(config Config) *Engine`
- `(e *Engine) Init() error`
- `(e *Engine) Handler(prefix string) http.Handler`

## Endpoints

Under `Prefix` (default `/pdf`):

| Method | Path | Returns |
| --- | --- | --- |
| `GET` | `/view/:id` | viewer page |
| `GET` | `/docs/:id` | `{"version", "pages"}` |
| `GET` | `/docs/:id/pages/:n` | page SVG (gzip) |

## Install

```bash
go get github.com/SORNISITH/pdf-engine
sudo apt install poppler-utils # the server needs pdfinfo and pdftocairo
mkdir pdfs && cp book.pdf pdfs/
go run ./example   # http://127.0.0.1:7274/pdf/view/book
```

## Viewer

| Action | Input |
| --- | --- |
| Jump | type page + Enter, `g` or `/` to focus, link `/pdf/view/<id>#page=12` |
| Prev / next | `‹` `›`, `←` `→` |
| First / last | `Home` `End` |
| Zoom | `−` `%` `+`, keys `-` `0` `+`, `Ctrl`+wheel / pinch |
| Layout | toolbar top (desktop), bottom (≤ 640px), light/dark auto |

## Limits

- Poppler is a separate program with its own license (GPL): it is not part of this module.
- No text select, search, links.
- Access check = your `Source`.
