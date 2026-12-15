package readers

import (
	"context"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var (
	notCommands  = map[string]bool{"help": true, "completion": true, "completions": true, "autocomplete": true, "version": true}
	noCrawl      = map[string]bool{"upgrade": true, "update": true, "self-update": true, "selfupdate": true, "uninstall": true}
	programRe    = regexp.MustCompile(`^[A-Za-z0-9][\w.-]*$`)
	scriptSuffix = regexp.MustCompile(`\.(m?js|py|sh)$`)
)

const minHelpChars = 40

type CrawlOptions struct {
	// MaxDepth is the levels of subcommands below the root. Default 3.
	MaxDepth int
	// MaxCommands is the help pages read after the root. Default 150.
	MaxCommands int
	// Concurrency is the help commands run at a time. Default 4.
	Concurrency int
}

func HelpArgv(base, words []string, form HelpForm) []string {
	out := append([]string{}, base...)
	switch form {
	case HelpSuffix:
		return append(append(out, words...), "help")
	case HelpPrefix:
		return append(append(out, "help"), words...)
	}
	return append(append(out, words...), string(form))
}

func helpText(r ExecResult) string {
	out := CleanHelp(r.Stdout)
	if len(strings.TrimSpace(out)) >= minHelpChars {
		return out
	}
	if errText := CleanHelp(r.Stderr); strings.TrimSpace(errText) != "" {
		return errText
	}
	return out
}

func usable(text string) bool {
	return len(strings.TrimSpace(text)) >= minHelpChars && !IsProbeError(text)
}

// AdvertisedHelpForm is the per-command help form the root page tells users to type, e.g. `aws <command> help`.
func AdvertisedHelpForm(text, name string) HelpForm {
	n := regexp.QuoteMeta(name)
	placeholder := `(?:<[^>\s]+>|\[[^\]\s]+\]|[A-Z_]{3,})`
	if regexp.MustCompile(`\b` + n + `(?:\s+` + placeholder + `)+\s+help\b`).MatchString(text) {
		return HelpSuffix
	}
	if regexp.MustCompile(`\b` + n + `\s+help\s+` + placeholder).MatchString(text) {
		return HelpPrefix
	}
	if regexp.MustCompile(`\b` + n + `(?:\s+` + placeholder + `)+\s+-h\b`).MatchString(text) {
		return HelpShort
	}
	return ""
}

func programName(base []string, root HelpPage) string {
	if root.Usage != "" {
		first := whitespace.Split(root.Usage, -1)[0]
		if programRe.MatchString(first) && strings.ToLower(first) != "usage" {
			return first
		}
	}
	last := "cli"
	if len(base) > 0 {
		last = base[len(base)-1]
	}
	return scriptSuffix.ReplaceAllString(filepath.Base(last), "")
}

func stripFlags(flags []*HelpFlag, keep func(*HelpFlag) bool) []CLIFlag {
	out := []CLIFlag{}
	for _, f := range flags {
		if keep == nil || keep(f) {
			out = append(out, f.CLIFlag)
		}
	}
	return out
}

type pending struct {
	path        []string
	description string
	depth       int
}

// CrawlCLI crawls `<bin> --help` and its subcommands' help, level by level, without an LLM.
func CrawlCLI(ctx context.Context, base []string, label string, exec Exec, o CrawlOptions) (CLIReadout, error) {
	if o.MaxDepth == 0 {
		o.MaxDepth = 3
	}
	if o.MaxCommands == 0 {
		o.MaxCommands = 150
	}
	if o.Concurrency == 0 {
		o.Concurrency = 4
	}
	if label == "" {
		label = strings.Join(base, " ")
	}
	if len(base) == 0 {
		return CLIReadout{}, &readError{"No CLI command given"}
	}
	var rootForm HelpForm
	rootText := ""
	for _, form := range []HelpForm{HelpLong, HelpShort, HelpPrefix} {
		r := exec(ctx, HelpArgv(base, nil, form))
		if r.Code == 127 && strings.TrimSpace(r.Stdout) == "" {
			return CLIReadout{}, &readError{"Couldn't run `" + label + "`: is it installed and on PATH?"}
		}
		if text := helpText(r); usable(text) {
			rootForm, rootText = form, text
			break
		}
	}
	if rootForm == "" {
		return CLIReadout{}, &readError{"`" + label + " --help` printed no help"}
	}
	root := ParseHelp(rootText, filepath.Base(base[len(base)-1]))
	name := programName(base, root)
	form := AdvertisedHelpForm(rootText, name)
	if form == "" {
		form = rootForm
	}
	globalFlags := stripFlags(root.Flags, nil)
	globalNames := map[string]bool{}
	for _, f := range globalFlags {
		globalNames[f.Name] = true
	}

	commands := []CLICommandInfo{}
	seen := map[string]bool{}
	truncated := false
	crawled := 0

	childrenOf := func(page HelpPage, parent []string, depth int) []pending {
		out := []pending{}
		for _, c := range page.Commands {
			if notCommands[c.Name] || (len(parent) > 0 && c.Name == parent[len(parent)-1]) {
				continue
			}
			p := append(append([]string{}, parent...), c.Name)
			if strings.Contains(c.Name, ":") {
				p = []string{c.Name}
			}
			key := strings.Join(p, " ")
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, pending{p, c.Description, depth})
		}
		return out
	}

	level := childrenOf(root, nil, 1)
	for len(level) > 0 {
		var mu sync.Mutex
		next := []pending{}
		results := make([]*CLICommandInfo, len(level))
		var toCrawl []int
		for i, item := range level {
			last := item.path[len(item.path)-1]
			if noCrawl[last] || item.depth > o.MaxDepth || crawled >= o.MaxCommands {
				if !noCrawl[last] {
					truncated = true
				}
				results[i] = &CLICommandInfo{Path: item.path, Description: item.description, Flags: []CLIFlag{}, NotCrawled: true}
				continue
			}
			crawled++
			toCrawl = append(toCrawl, i)
		}
		work := make(chan int)
		var wg sync.WaitGroup
		for w := 0; w < min(o.Concurrency, len(toCrawl)); w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range work {
					item := level[i]
					text := helpText(exec(ctx, HelpArgv(base, item.path, form)))
					info := &CLICommandInfo{Path: item.path, Description: item.description, Flags: []CLIFlag{}}
					results[i] = info
					if !usable(text) || text == rootText {
						continue
					}
					page := ParseHelp(text, append([]string{name}, item.path...)...)
					if info.Description == "" {
						info.Description = page.Description
					}
					info.Usage = page.Usage
					info.Flags = stripFlags(page.Flags, func(f *HelpFlag) bool { return !f.Global && !globalNames[f.Name] })
					mu.Lock()
					next = append(next, childrenOf(page, item.path, item.depth+1)...)
					mu.Unlock()
				}
			}()
		}
		for _, i := range toCrawl {
			work <- i
		}
		close(work)
		wg.Wait()
		for _, info := range results {
			if info != nil {
				commands = append(commands, *info)
			}
		}
		sort.SliceStable(next, func(a, b int) bool { return strings.Join(next[a].path, " ") < strings.Join(next[b].path, " ") })
		level = next
	}
	sort.SliceStable(commands, func(a, b int) bool { return strings.Join(commands[a].Path, " ") < strings.Join(commands[b].Path, " ") })
	return CLIReadout{
		Bin: label, Name: name, HelpForm: form, Description: root.Description, Usage: root.Usage,
		GlobalFlags: globalFlags, Commands: commands, Truncated: truncated,
	}, nil
}
