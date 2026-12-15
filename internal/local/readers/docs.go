package readers

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	docFile         = regexp.MustCompile(`(?i)\.(md|mdx|markdown|txt|html?|rst)$`)
	markdownLink    = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+)\)`)
	frontmatterLine = regexp.MustCompile(`(?m)^---\r?\n[\s\S]*?^title:\s*["']?(.+?)["']?\s*$`)
	mdHeading       = regexp.MustCompile(`(?m)^#\s+(.+)$`)
	htmlTitle       = regexp.MustCompile(`(?i)<title>([^<]+)</title>`)
	htmlH1          = regexp.MustCompile(`(?i)<h1[^>]*>([^<]+)</h1>`)
	htmlType        = regexp.MustCompile(`(?i)text/html`)
)

const maxDocPages = 200

func titleOf(text, fallback string) string {
	if m := frontmatterLine.FindStringSubmatch(head(text, 2000)); m != nil {
		return m[1]
	}
	for _, re := range []*regexp.Regexp{mdHeading, htmlTitle, htmlH1} {
		if m := re.FindStringSubmatch(text); m != nil {
			return strings.TrimSpace(m[1])
		}
	}
	return fallback
}

func walkDocs(target string, out *[]string) error {
	if len(*out) >= maxDocPages {
		return nil
	}
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		if docFile.MatchString(target) {
			*out = append(*out, target)
		}
		return nil
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules" {
			continue
		}
		if err := walkDocs(filepath.Join(target, e.Name()), out); err != nil {
			return err
		}
	}
	return nil
}

func absFrom(dir, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	abs, _ := filepath.Abs(filepath.Join(dir, p))
	return abs
}

// ReadDocsFiles lists local docs files (or folders of them), with each page's title.
func ReadDocsFiles(targets []string, dir string) ([]DocsPage, error) {
	files := []string{}
	for _, t := range targets {
		if err := walkDocs(absFrom(dir, t), &files); err != nil {
			return nil, err
		}
	}
	if len(files) > maxDocPages {
		files = files[:maxDocPages]
	}
	base := absFrom(dir, ".")
	pages := []DocsPage{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		location := file
		if rel, err := filepath.Rel(base, file); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			location = rel
		}
		pages = append(pages, DocsPage{Location: location, Title: titleOf(string(data), filepath.Base(file))})
	}
	return pages, nil
}

// ReadDocsURL lists the pages in the site's llms.txt, or just the URL itself when there isn't one.
func ReadDocsURL(ctx context.Context, raw string, client *http.Client, timeout time.Duration) []DocsPage {
	if client == nil {
		client = http.DefaultClient
	}
	if timeout == 0 {
		timeout = 15 * time.Second
	}
	fallback := []DocsPage{{Location: raw, Title: raw}}
	base, err := url.Parse(raw)
	if err != nil {
		return fallback
	}
	dirURL := *base
	if !strings.HasSuffix(dirURL.Path, "/") {
		dirURL.Path += "/"
	}
	candidates := []string{dirURL.ResolveReference(&url.URL{Path: "llms.txt"}).String()}
	if root := base.ResolveReference(&url.URL{Path: "/llms.txt"}).String(); root != candidates[0] {
		candidates = append(candidates, root)
	}
	for _, candidate := range candidates {
		if pages := fetchLLMsTxt(ctx, candidate, client, timeout); len(pages) > 0 {
			return pages
		}
	}
	return fallback
}

func fetchLLMsTxt(ctx context.Context, u string, client *http.Client, timeout time.Duration) []DocsPage {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 || htmlType.MatchString(resp.Header.Get("Content-Type")) {
		return nil
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
	pages := []DocsPage{}
	seen := map[string]bool{}
	for _, m := range markdownLink.FindAllStringSubmatch(string(data), -1) {
		if seen[m[2]] {
			continue
		}
		seen[m[2]] = true
		pages = append(pages, DocsPage{Location: m[2], Title: strings.TrimSpace(m[1])})
		if len(pages) >= maxDocPages {
			break
		}
	}
	return pages
}
