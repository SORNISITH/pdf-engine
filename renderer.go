package pdfengine

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// PageSize [Public]: page size in points.
type PageSize struct {
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Renderer [Interface]: reads page sizes and renders pages.
type Renderer interface {
	Info(ctx context.Context, file string) ([]PageSize, error)
	Page(ctx context.Context, file string, page int, out string) error
}

// Poppler [Public]: renderer that uses pdfinfo and pdftocairo.
type Poppler struct{}

var pageLine = regexp.MustCompile(`Page\s+(\d+)\s+(size|rot):\s+([\d.]+)(?:\s+x\s+([\d.]+))?`)

// Info [Public]: returns the page sizes of a file.
func (Poppler) Info(ctx context.Context, file string) ([]PageSize, error) {
	out, err := run(ctx, "pdfinfo", "-f", "1", "-l", "100000", file)
	if err != nil {
		return nil, err
	}
	var pages []PageSize
	for _, m := range pageLine.FindAllStringSubmatch(out, -1) {
		n, _ := strconv.Atoi(m[1])
		a, _ := strconv.ParseFloat(m[3], 64)
		if m[2] == "size" {
			b, _ := strconv.ParseFloat(m[4], 64)
			pages = append(pages, PageSize{a, b})
		} else if (int(a) == 90 || int(a) == 270) && n <= len(pages) {
			p := &pages[n-1]
			p.W, p.H = p.H, p.W
		}
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("no pages found")
	}
	return pages, nil
}

// Page [Public]: writes one page as SVG.
func (Poppler) Page(ctx context.Context, file string, page int, out string) error {
	n := strconv.Itoa(page)
	_, err := run(ctx, "pdftocairo", "-svg", "-f", n, "-l", n, file, out)
	return err
}

// run [Private]: runs a command and returns its output.
func run(ctx context.Context, name string, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}
