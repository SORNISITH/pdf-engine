// Package pdfengine:
//
//	pdf := pdfengine.New(pdfengine.Config{Router: r, Middleware: []gin.HandlerFunc{auth.RequireAuth()}})
//	err := pdf.Init()
//
// Routes: GET {Prefix}/view/:id  {Prefix}/docs/:id  {Prefix}/docs/:id/pages/:n
// Custom: Config{Source: mySource, Renderer: myRenderer, CacheDir: "./data/pdf", Prefix: "/books"}
// No gin: http.Handle("/pdf/", pdf.Handler("/pdf"))
package pdfengine

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
)

var ErrNotFound = errors.New("document or page not found")

// Source [Interface]: maps a document ID to a local file.
type Source interface {
	Path(ctx context.Context, id string) (string, error)
}

// DirSource [Public]: serves <dir>/<id>.pdf files.
type DirSource string

var validID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Path [Public]: returns the file path of a document.
func (d DirSource) Path(_ context.Context, id string) (string, error) {
	if !validID.MatchString(id) {
		return "", ErrNotFound
	}
	return filepath.Join(string(d), id+".pdf"), nil
}

// Files [Public]: maps document IDs to file paths.
type Files map[string]string

// Path [Public]: returns the file path of a document.
func (f Files) Path(_ context.Context, id string) (string, error) {
	if path, ok := f[id]; ok {
		return path, nil
	}
	return "", ErrNotFound
}

// Sources [Public]: uses the first source that has the document.
type Sources []Source

// Path [Public]: returns the file path of a document.
func (s Sources) Path(ctx context.Context, id string) (string, error) {
	for _, src := range s {
		path, err := src.Path(ctx, id)
		if err != nil {
			continue
		}
		if _, statErr := os.Stat(path); statErr == nil {
			return path, nil
		}
	}
	return "", ErrNotFound
}

// Config [Public]: settings and dependencies.
type Config struct {
	Source    Source        // default DirSource("./pdfs")
	Renderer  Renderer      // default Poppler{}
	CacheDir  string        // default ./.pdfcache
	CacheSize int64         // default 1 << 30 (1 GB), the pages nobody opened for the longest time go first
	Workers   int           // concurrent renders, default 2
	Timeout   time.Duration // per render, default 20s
	Logger    *slog.Logger  // default slog.Default()

	Scale float64 // size of the bar and the page, default 1.5, 0.5 to 3; phones keep 1

	Router     gin.IRouter       // set -> Init mounts routes
	Prefix     string            // default "/pdf"
	Middleware []gin.HandlerFunc // e.g. auth.RequireAuth()
}

// Engine [Public]: PDF viewer module.
type Engine struct {
	cfg   Config
	slots chan struct{}
	info  sync.Map     // key -> []PageSize
	used  atomic.Int64 // bytes in CacheDir
	clean sync.Mutex
}

// New [Public]: creates the engine.
func New(cfg Config) *Engine {
	if cfg.Source == nil {
		cfg.Source = DirSource("./pdfs")
	}
	if cfg.Renderer == nil {
		cfg.Renderer = Poppler{}
	}
	if cfg.Scale == 0 {
		cfg.Scale = 1.5
	}
	if cfg.CacheDir == "" {
		cfg.CacheDir = "./.pdfcache"
	}
	if cfg.CacheSize <= 0 {
		cfg.CacheSize = 1 << 30
	}
	if cfg.Workers <= 0 {
		cfg.Workers = 2
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 20 * time.Second
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	cfg.Prefix = "/" + strings.Trim(strings.TrimSpace(cfg.Prefix), "/")
	if cfg.Prefix == "/" {
		cfg.Prefix = "/pdf"
	}
	return &Engine{cfg: cfg, slots: make(chan struct{}, cfg.Workers)}
}

// Init [Public]: creates the cache, checks the tools and mounts the routes.
func (e *Engine) Init() error {
	if !(e.cfg.Scale >= 0.5 && e.cfg.Scale <= 3) {
		return errors.New("pdf-engine: Scale must be 0.5 to 3")
	}
	if _, ok := e.cfg.Renderer.(Poppler); ok {
		for _, tool := range []string{"pdfinfo", "pdftocairo"} {
			if _, err := exec.LookPath(tool); err != nil {
				return fmt.Errorf("%s missing (install poppler-utils): %w", tool, err)
			}
		}
	}
	if err := os.MkdirAll(e.cfg.CacheDir, 0o700); err != nil {
		return err
	}
	if err := e.prune(); err != nil {
		return fmt.Errorf("pdf-engine: %w", err)
	}
	if e.cfg.Router != nil {
		base := ""
		if group, ok := e.cfg.Router.(interface{ BasePath() string }); ok {
			base = strings.TrimRight(group.BasePath(), "/")
		}
		handlers := append(append([]gin.HandlerFunc{}, e.cfg.Middleware...), gin.WrapH(e.Handler(base+e.cfg.Prefix)))
		e.cfg.Router.GET(e.cfg.Prefix+"/*path", handlers...)
	}
	return nil
}

// open [Private]: returns the file and cache key of a document.
func (e *Engine) open(ctx context.Context, id string) (file, key string, err error) {
	if file, err = e.cfg.Source.Path(ctx, id); err != nil {
		return
	}
	st, err := os.Stat(file)
	if err != nil {
		return "", "", ErrNotFound
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d", file, st.Size(), st.ModTime().UnixNano())))
	return file, fmt.Sprintf("%x", sum[:12]), nil
}

// pages [Private]: returns the page sizes of a document.
func (e *Engine) pages(ctx context.Context, file, key string) ([]PageSize, error) {
	if v, ok := e.info.Load(key); ok {
		return v.([]PageSize), nil
	}
	ctx, cancel := context.WithTimeout(ctx, e.cfg.Timeout)
	defer cancel()
	p, err := e.cfg.Renderer.Info(ctx, file)
	if err == nil {
		e.info.Store(key, p)
	}
	return p, err
}

// render [Private]: returns the cached SVG file of a page.
func (e *Engine) render(ctx context.Context, file, key string, page int) (string, error) {
	out := filepath.Join(e.cfg.CacheDir, fmt.Sprintf("%s-%d.svgz", key, page))
	if _, err := os.Stat(out); err == nil {
		now := time.Now()
		_ = os.Chtimes(out, now, now) // opened now, so it stays longer
		return out, nil
	}
	select {
	case e.slots <- struct{}{}:
		defer func() { <-e.slots }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if _, err := os.Stat(out); err == nil {
		return out, nil
	}
	tmp, err := os.MkdirTemp(e.cfg.CacheDir, "tmp-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	svg, gz := filepath.Join(tmp, "p.svg"), filepath.Join(tmp, "p.svgz")
	ctx, cancel := context.WithTimeout(ctx, e.cfg.Timeout)
	defer cancel()
	if err := e.cfg.Renderer.Page(ctx, file, page, svg); err != nil {
		return "", err
	}
	if err := compress(svg, gz); err != nil {
		return "", err
	}
	info, err := os.Stat(gz)
	if err != nil {
		return "", err
	}
	if err := os.Rename(gz, out); err != nil {
		return "", err
	}
	if e.used.Add(info.Size()) > e.cfg.CacheSize {
		if err := e.prune(); err != nil {
			e.cfg.Logger.Error("pdf-engine: clean the cache", "error", err)
		}
	}
	return out, nil
}

var cached = regexp.MustCompile(`^[0-9a-f]{24}-[0-9]+\.svgz$`)

// prune [Private]: counts the cache; over CacheSize the oldest pages go until 80% is left.
func (e *Engine) prune() error {
	e.clean.Lock()
	defer e.clean.Unlock()
	entries, err := os.ReadDir(e.cfg.CacheDir)
	if err != nil {
		return err
	}
	var pages []os.FileInfo
	var total int64
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue // gone already
		}
		if cached.MatchString(info.Name()) {
			pages, total = append(pages, info), total+info.Size()
		} else if info.IsDir() && strings.HasPrefix(info.Name(), "tmp-") && time.Since(info.ModTime()) > time.Hour {
			_ = os.RemoveAll(filepath.Join(e.cfg.CacheDir, info.Name())) // left after a crash
		}
	}
	if total > e.cfg.CacheSize {
		slices.SortFunc(pages, func(a, b os.FileInfo) int { return a.ModTime().Compare(b.ModTime()) })
		for _, page := range pages[:len(pages)-1] {
			if total <= e.cfg.CacheSize/5*4 {
				break
			}
			if err := os.Remove(filepath.Join(e.cfg.CacheDir, page.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			total -= page.Size()
		}
	}
	e.used.Store(total)
	return nil
}

// compress [Private]: writes a gzip copy of a file.
func compress(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	w := gzip.NewWriter(f)
	if _, err := io.Copy(w, in); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return f.Close()
}
