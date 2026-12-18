package config

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

// Matcher finds an entity's names in text, case-insensitively, with no letter or digit right before or after.
type Matcher struct {
	patterns []*regexp.Regexp
}

func NewMatcher(names []string) *Matcher {
	seen := map[string]bool{}
	terms := []string{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n != "" && !seen[n] {
			seen[n] = true
			terms = append(terms, n)
		}
	}
	if len(terms) == 0 {
		return nil
	}
	sort.SliceStable(terms, func(i, j int) bool { return len(terms[i]) > len(terms[j]) })
	m := &Matcher{}
	for _, t := range terms {
		m.patterns = append(m.patterns, regexp.MustCompile("(?i)"+regexp.QuoteMeta(t)))
	}
	return m
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

func bounded(text string, start, end int) bool {
	if start > 0 {
		r, _ := utf8.DecodeLastRuneInString(text[:start])
		if isWordRune(r) {
			return false
		}
	}
	if end < len(text) {
		r, _ := utf8.DecodeRuneInString(text[end:])
		if isWordRune(r) {
			return false
		}
	}
	return true
}

// All returns the byte offsets of every match, in order.
func (m *Matcher) All(text string) []int {
	if m == nil {
		return nil
	}
	found := map[int]bool{}
	for _, p := range m.patterns {
		for _, loc := range p.FindAllStringIndex(text, -1) {
			if bounded(text, loc[0], loc[1]) {
				found[loc[0]] = true
			}
		}
	}
	out := make([]int, 0, len(found))
	for i := range found {
		out = append(out, i)
	}
	sort.Ints(out)
	return out
}

// First returns the byte offset of the first match, or -1.
func (m *Matcher) First(text string) int {
	all := m.All(text)
	if len(all) == 0 {
		return -1
	}
	return all[0]
}

// Last returns the byte offset of the last match, or -1.
func (m *Matcher) Last(text string) int {
	all := m.All(text)
	if len(all) == 0 {
		return -1
	}
	return all[len(all)-1]
}

func (m *Matcher) Test(text string) bool { return m.First(text) >= 0 }

var schemeOrWWW = regexp.MustCompile(`^(?:https?://)?(?:www\.)?`)

func DomainStem(domain string) string {
	host := schemeOrWWW.ReplaceAllString(domain, "")
	host, _, _ = strings.Cut(host, "/")
	stem, _, _ := strings.Cut(host, ".")
	return stem
}

func NamesFor(e types.Entity) []string {
	names := append([]string{e.Name}, e.Aliases...)
	if e.Domain != "" {
		names = append(names, e.Domain, DomainStem(e.Domain))
	}
	return names
}

func Mentions(text string, e types.Entity) bool { return NewMatcher(NamesFor(e)).Test(text) }
