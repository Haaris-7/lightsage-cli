package capture

import (
	"encoding/base64"
	"net/url"
	"regexp"
	"strings"
)

var placeholderHosts = []string{
	"example.com", "example.org", "example.net", "localhost", "127.0.0.1", "0.0.0.0", "your-domain.com", "yourdomain.com",
	"your-site.com", "your-api.com", "yourapi.com", "my-app.com", "myapp.com", "test.com", "placeholder.com", "foo.com",
	"bar.com", "httpbin.org",
}

var (
	urlInText    = regexp.MustCompile("https?://[^\\s\"'<>\\])+,`;|]+")
	wholeURL     = regexp.MustCompile(`^https?://\S+$`)
	trailing     = regexp.MustCompile(`[.:!?*'"]+$`)
	textFragment = regexp.MustCompile(`#:~:.*$`)
	hashes       = regexp.MustCompile(`#+$`)
	imageService = regexp.MustCompile(`^https://(?:images\.openai\.com/|www\.google\.com/s2/favicons\?|encrypted-tbn\d\.gstatic\.com/|th\.bing\.com/th\?|services\.bingapis\.com/favicon\?)`)
)

func CleanURL(u string) string {
	u = textFragment.ReplaceAllString(u, "")
	u = trailing.ReplaceAllString(u, "")
	return hashes.ReplaceAllString(u, "")
}

func isWholeURL(v string) bool { return wholeURL.MatchString(v) }

func ParseURL(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil
	}
	return u
}

func hostname(u *url.URL) string { return strings.ToLower(u.Hostname()) }

func HostOf(raw string) string {
	u := ParseURL(raw)
	if u == nil {
		return ""
	}
	return strings.TrimPrefix(hostname(u), "www.")
}

func pathname(u *url.URL) string {
	if u.Path == "" {
		return "/"
	}
	return u.Path
}

func IsPageURL(raw string) bool {
	parts := strings.SplitN(raw, "/", 4)
	if len(parts) > 2 && strings.Contains(parts[2], "*") {
		return false
	}
	u := ParseURL(raw)
	if u == nil {
		return false
	}
	host := hostname(u)
	if host == "" {
		return false
	}
	for _, p := range placeholderHosts {
		if host == p || strings.HasSuffix(host, "."+p) {
			return false
		}
	}
	return true
}

// ExtractURLs returns the page URLs in prose, in order, without duplicates or placeholder hosts.
func ExtractURLs(text string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, m := range urlInText.FindAllString(text, -1) {
		u := CleanURL(m)
		if !seen[u] {
			seen[u] = true
			if IsPageURL(u) {
				out = append(out, u)
			}
		}
	}
	return out
}

var searchResultsPaths = map[string]string{
	"google.com": "/search", "bing.com": "/search", "duckduckgo.com": "/", "html.duckduckgo.com": "/html",
	"lite.duckduckgo.com": "/lite", "search.brave.com": "/search", "search.yahoo.com": "/search",
}

func IsSearchResultsPage(raw string) bool {
	u := ParseURL(raw)
	if u == nil {
		return false
	}
	host := strings.TrimPrefix(hostname(u), "www.")
	resultsPath, ok := searchResultsPaths[host]
	if !ok {
		return false
	}
	p := strings.TrimRight(u.Path, "/")
	if p == "" {
		p = "/"
	}
	if p != resultsPath && !(host == "duckduckgo.com" && p == "/html") {
		return false
	}
	for _, param := range strings.Split(u.RawQuery, "&") {
		name, _, _ := strings.Cut(param, "=")
		if name == "q" || name == "p" || name == "query" {
			return true
		}
	}
	return false
}

func SearchQueryOf(raw string) string {
	u := ParseURL(raw)
	if u == nil {
		return ""
	}
	q := u.Query()
	for _, k := range []string{"q", "p", "query"} {
		if q.Has(k) {
			return q.Get(k)
		}
	}
	return ""
}

func IsImageServiceURL(raw string) bool { return imageService.MatchString(raw) }

// UnwrapRedirect returns the page behind a search engine's click-through link, or "" for an ad.
func UnwrapRedirect(raw string) string {
	u := ParseURL(raw)
	if u == nil {
		return ""
	}
	host := strings.TrimPrefix(hostname(u), "www.")
	p := pathname(u)
	q := u.Query()
	if strings.HasSuffix(host, "duckduckgo.com") {
		if p == "/y.js" {
			return ""
		}
		if strings.TrimRight(p, "/") == "/l" {
			if t := q.Get("uddg"); strings.HasPrefix(t, "http") {
				return t
			}
			return ""
		}
	}
	if strings.HasSuffix(host, "bing.com") && strings.HasPrefix(p, "/aclick") {
		return ""
	}
	if strings.HasSuffix(host, "bing.com") && strings.TrimRight(p, "/") == "/ck/a" {
		encoded := q.Get("u")
		if !strings.HasPrefix(encoded, "a1") {
			return ""
		}
		data, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(encoded[2:], "="))
		if err != nil {
			return ""
		}
		if t := string(data); strings.HasPrefix(t, "http") {
			return t
		}
		return ""
	}
	if (host == "google.com" || strings.HasSuffix(host, ".google.com")) && p == "/url" {
		t := q.Get("q")
		if !q.Has("q") {
			t = q.Get("url")
		}
		if strings.HasPrefix(t, "http") {
			return t
		}
		return ""
	}
	return raw
}

// OnDomain says whether raw is on domain or one of its subdomains.
func OnDomain(raw, domain string) bool {
	host := HostOf(raw)
	target := strings.ToLower(domain)
	target = strings.TrimPrefix(strings.TrimPrefix(target, "https://"), "http://")
	target = strings.TrimPrefix(target, "www.")
	target, _, _ = strings.Cut(target, "/")
	return host != "" && target != "" && (host == target || strings.HasSuffix(host, "."+target))
}

func PathOf(raw string) string {
	if u := ParseURL(raw); u != nil {
		return pathname(u)
	}
	return raw
}
