package readers

import (
	"regexp"
	"strings"
	"unicode"
)

type HelpCommand struct {
	Name        string
	Description string
	Section     string
}

type HelpFlag struct {
	CLIFlag
	// Global is set for flags listed under a global, inherited or common flags section.
	Global bool
}

type HelpPage struct {
	Description string
	Usage       string
	Commands    []*HelpCommand
	Flags       []*HelpFlag
}

var (
	ansi             = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07|\x1b[()][A-Za-z0-9]`)
	overstrike       = regexp.MustCompile(`.\x08`)
	crlf             = regexp.MustCompile(`\r\n?`)
	headerRe         = regexp.MustCompile(`^(\s{0,2})([A-Za-z][A-Za-z0-9 ,/&'-]{0,60}?)(?:\s*\([^)]{0,120}\))?\s*:?\s*$`)
	inlineUsage      = regexp.MustCompile(`(?i)^\s{0,2}usage\s*:\s*(\S.*)$`)
	commandsTitle    = regexp.MustCompile(`(?i)\b(sub)?commands?\b|\boperations\b|\bresources\b|\bservices\b|\btopics\b|\bsubgroups?\b|\bgroups\b`)
	notCommandsTitle = regexp.MustCompile(`(?i)\b(usage|examples?|flags?|options?|arguments?|parameters?|args|environment|env vars?|learn more|see also|help topics|description|version|authors?|copyright|notes?|feedback|docs|documentation|aliases|exit|return codes?|status codes?|formats?)\b`)
	flagsTitle       = regexp.MustCompile(`(?i)\b(flags?|options?)\b`)
	globalTitle      = regexp.MustCompile(`(?i)\b(global|inherited|common)\b`)
	positionalTitle  = regexp.MustCompile(`(?i)\b(positional arguments|arguments|args)\b`)
	descriptionTitle = regexp.MustCompile(`(?i)^(description|about)$`)
	usageTitle       = regexp.MustCompile(`(?i)^usage$`)
	helpTopics       = regexp.MustCompile(`(?i)help topics`)
	commandNameRe    = regexp.MustCompile(`^[a-z0-9][A-Za-z0-9_.:-]*[A-Za-z0-9]$|^[a-z]$`)
	nameRe           = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]*$`)
	fileName         = regexp.MustCompile(`(?i)\.(pdf|json|txt|csv|ya?ml|png|jpe?g|gif|md|html?|xml|zip|tar|gz|tgz|js|ts|py|sh|toml|env|log|ini|conf)$`)
	aliasToken       = regexp.MustCompile(`^\((?:[\w-]+,?\s*)+\)$`)
	choicesRe        = regexp.MustCompile(`^\s+\{([A-Za-z0-9_.:,-]+)\}\s*(.*)$`)
	gap              = regexp.MustCompile(`\s{2,}`)
	probeError       = regexp.MustCompile(`(?i)unknown (?:option|flag|argument|command)|unrecognized (?:option|argument)|invalid option|no such option`)
	hasLetter        = regexp.MustCompile(`[A-Za-z]`)
	hasUpper         = regexp.MustCompile(`[A-Z]`)
	whitespace       = regexp.MustCompile(`\s+`)
	nameSeparators   = regexp.MustCompile(`[\s,|]+`)
	rowLead          = regexp.MustCompile(`^[-–—:]\s+`)
	singleSpace      = regexp.MustCompile(`^([A-Za-z0-9][\w:.-]*(?:\s*[,|]\s*[A-Za-z0-9][\w:.-]*)*) (\S.*)$`)
	flagVariant      = regexp.MustCompile(`^(--?[A-Za-z0-9?#][\w.-]*)(?:[=\s]+(.*))?$`)
	flagSeparator    = regexp.MustCompile(`,\s*-`)
	dollarPrompt     = regexp.MustCompile(`^\$\s+`)
	bullet           = regexp.MustCompile(`^(?:[*•+]|-)\s+`)
	argTail          = regexp.MustCompile(`\s+[[<].*$`)
	startsUpper      = regexp.MustCompile(`^[A-Z(]`)
)

var notFlags = map[string]bool{"--help": true, "--version": true, "-h": true}

func CleanHelp(text string) string {
	text = ansi.ReplaceAllString(text, "")
	text = overstrike.ReplaceAllString(text, "")
	text = crlf.ReplaceAllString(text, "\n")
	return strings.ReplaceAll(text, "\t", "    ")
}

// IsProbeError is true when the output says the CLI didn't understand the help probe.
func IsProbeError(text string) bool {
	return probeError.MatchString(head(text, 500))
}

func head(text string, n int) string {
	r := []rune(text)
	if len(r) > n {
		return string(r[:n])
	}
	return text
}

func IsCommandName(name string) bool {
	return commandNameRe.MatchString(name) && hasLetter.MatchString(name) && !fileName.MatchString(name)
}

type sectionKind int

const (
	sectionIntro sectionKind = iota
	sectionUsage
	sectionDescription
	sectionCommands
	sectionMaybeCommands
	sectionFlags
	sectionPositional
	sectionOther
)

type section struct {
	kind   sectionKind
	title  string
	global bool
}

func indentOf(line string) int {
	return len(line) - len(strings.TrimLeftFunc(line, unicode.IsSpace))
}

func sectionFor(title string) section {
	t := strings.TrimSpace(title)
	switch {
	case usageTitle.MatchString(t):
		return section{sectionUsage, t, false}
	case descriptionTitle.MatchString(t):
		return section{sectionDescription, t, false}
	case commandsTitle.MatchString(t) && !helpTopics.MatchString(t):
		return section{sectionCommands, t, false}
	case flagsTitle.MatchString(t):
		return section{sectionFlags, t, globalTitle.MatchString(t)}
	case positionalTitle.MatchString(t):
		return section{sectionPositional, t, false}
	case notCommandsTitle.MatchString(t):
		return section{sectionOther, t, false}
	}
	return section{sectionMaybeCommands, t, false}
}

func headerTitle(line string) (string, bool) {
	if indentOf(line) > 2 || gap.MatchString(strings.TrimSpace(line)) {
		return "", false
	}
	m := headerRe.FindStringSubmatch(line)
	if m == nil {
		return "", false
	}
	title := strings.TrimSpace(m[2])
	upper := hasUpper.MatchString(title) && title == strings.ToUpper(title)
	if !strings.HasSuffix(strings.TrimRightFunc(line, unicode.IsSpace), ":") && !upper {
		return "", false
	}
	if len(whitespace.Split(title, -1)) > 6 {
		return "", false
	}
	return title, true
}

func fields(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return []string{""}
	}
	return whitespace.Split(s, -1)
}

func commandName(nameColumn string, skip map[string]bool) string {
	tokens := fields(nameColumn)
	var kept []string
	for _, t := range tokens {
		if !aliasToken.MatchString(t) {
			kept = append(kept, t)
		}
	}
	if len(kept) > 0 {
		tokens = kept
	}
	for len(tokens) > 1 && skip[tokens[0]] {
		tokens = tokens[1:]
	}
	var headWords []string
	for _, t := range tokens {
		if t != "" && strings.ContainsRune("[<-", rune(t[0])) {
			break
		}
		headWords = append(headWords, t)
	}
	if len(headWords) == 0 {
		return ""
	}
	joined := strings.Join(headWords, " ")
	var parts []string
	for _, p := range nameSeparators.Split(joined, -1) {
		if p != "" {
			parts = append(parts, strings.TrimSuffix(p, ":"))
		}
	}
	isAliasList := (strings.Contains(joined, ",") || strings.Contains(joined, "|")) && len(parts) <= 4
	if isAliasList {
		for _, p := range parts {
			if !nameRe.MatchString(p) {
				isAliasList = false
			}
		}
	}
	names := []string{trimOneOf(headWords[0], ":,")}
	if isAliasList {
		names = parts
	}
	name := names[0]
	if len(name) <= 2 && len(names) > 1 {
		for _, n := range names {
			if len(n) > len(name) {
				name = n
			}
		}
	}
	if IsCommandName(name) && !skip[name] {
		return name
	}
	return ""
}

func trimOneOf(s, chars string) string {
	if s != "" && strings.ContainsRune(chars, rune(s[len(s)-1])) {
		return s[:len(s)-1]
	}
	return s
}

func splitRow(text string) (string, string) {
	loc := gap.FindStringIndex(text)
	if loc == nil {
		return text, ""
	}
	return text[:loc[0]], strings.TrimSpace(rowLead.ReplaceAllString(text[loc[1]:], ""))
}

// singleSpaceRow reads a cobra row padded with one space: `customers Customer operations`.
func singleSpaceRow(text string) (string, string, bool) {
	m := singleSpace.FindStringSubmatch(text)
	if m == nil {
		return "", "", false
	}
	first := whitespace.Split(m[2], -1)[0]
	runes := []rune(first)
	lead := ""
	if strings.ContainsRune("([*", runes[0]) {
		if len(runes) > 1 {
			lead = string(runes[1])
		}
	} else {
		lead = string(runes[0])
	}
	if lead != strings.ToUpper(lead) || lead == strings.ToLower(lead) {
		return "", "", false
	}
	if len(runes) > 1 && first == strings.ToUpper(first) {
		return "", "", false
	}
	return m[1], m[2], true
}

func splitFlagVariants(spec string) []string {
	var out []string
	start := 0
	for _, loc := range flagSeparator.FindAllStringIndex(spec, -1) {
		out = append(out, spec[start:loc[0]])
		start = loc[1] - 1
	}
	return append(out, spec[start:])
}

func parseFlagSpec(spec string) (CLIFlag, bool) {
	if !strings.HasPrefix(spec, "-") {
		return CLIFlag{}, false
	}
	var long, short, arg string
	for _, variant := range splitFlagVariants(spec) {
		m := flagVariant.FindStringSubmatch(strings.TrimSpace(variant))
		if m == nil {
			return CLIFlag{}, false
		}
		flag := m[1]
		if strings.HasPrefix(flag, "--") {
			if long == "" {
				long = flag
			}
		} else if short == "" {
			short = flag
		}
		if value := strings.TrimSpace(m[2]); value != "" && arg == "" {
			arg = value
		}
	}
	name := long
	if name == "" {
		name = short
	}
	if name == "" {
		return CLIFlag{}, false
	}
	out := CLIFlag{Name: name, Arg: arg}
	if long != "" && short != "" {
		out.Short = short
	}
	return out, true
}

// ParseHelp reads one help page: its description, usage, subcommands and flags. It handles cobra, click,
// argparse, clap, commander and oclif layouts. skip lists words that may lead a row and aren't the
// command's name: the binary and the page's own path.
func ParseHelp(raw string, skip ...string) HelpPage {
	skipSet := map[string]bool{}
	for _, s := range skip {
		skipSet[s] = true
	}
	lines := strings.Split(CleanHelp(raw), "\n")
	page := HelpPage{Commands: []*HelpCommand{}, Flags: []*HelpFlag{}}
	var intro, usage, description []string
	seen := map[string]bool{}
	sec := section{kind: sectionIntro}
	blankSinceHeader := false
	rowIndent := -1
	var lastCommand *HelpCommand
	var lastFlag *HelpFlag
	var choices map[string]bool

	addCommand := func(name, desc string) {
		if seen[name] {
			lastCommand = nil
			return
		}
		seen[name] = true
		lastCommand = &HelpCommand{Name: name, Description: desc, Section: sec.title}
		page.Commands = append(page.Commands, lastCommand)
	}

	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			blankSinceHeader = true
			if sec.kind == sectionIntro && len(intro) > 0 {
				intro = append(intro, "")
			}
			continue
		}
		if m := inlineUsage.FindStringSubmatch(line); m != nil {
			sec = section{sectionUsage, "Usage", false}
			usage = append(usage, strings.TrimSpace(m[1]))
			blankSinceHeader = false
			continue
		}
		if title, ok := headerTitle(line); ok {
			sec = sectionFor(title)
			blankSinceHeader = false
			rowIndent = -1
			lastCommand, lastFlag, choices = nil, nil, nil
			continue
		}
		indent := indentOf(line)
		text := strings.TrimSpace(line)

		switch sec.kind {
		case sectionIntro:
			intro = append(intro, text)
		case sectionUsage:
			if !blankSinceHeader {
				usage = append(usage, dollarPrompt.ReplaceAllString(text, ""))
			} else if indent > 0 {
				description = append(description, text)
			}
		case sectionDescription:
			description = append(description, text)
		case sectionOther:
		default:
			if m := choicesRe.FindStringSubmatch(line); m != nil {
				choices = map[string]bool{}
				var names []string
				for _, n := range strings.Split(m[1], ",") {
					if IsCommandName(n) && !choices[n] {
						choices[n] = true
						names = append(names, n)
					}
				}
				rowIndent = -1
				for _, n := range names {
					addCommand(n, "")
				}
				continue
			}
			if choices != nil {
				nameColumn, desc := splitRow(text)
				var existing *HelpCommand
				for _, c := range page.Commands {
					if c.Name == strings.TrimSpace(nameColumn) {
						existing = c
						break
					}
				}
				if existing != nil && choices[existing.Name] {
					existing.Description = desc
					lastCommand, lastFlag = existing, nil
					rowIndent = indent
					continue
				}
			}
			if rowIndent < 0 {
				rowIndent = indent
			}
			if indent > rowIndent && !strings.HasPrefix(text, "-") {
				if lastFlag != nil {
					lastFlag.Description = strings.TrimSpace(lastFlag.Description + " " + text)
				} else if lastCommand != nil {
					lastCommand.Description = strings.TrimSpace(lastCommand.Description + " " + text)
				}
				continue
			}
			if indent < rowIndent && indent == 0 {
				sec = section{kind: sectionOther}
				continue
			}
			if strings.HasPrefix(text, "-") {
				lastCommand = nil
				spec, desc := splitRow(text)
				flag, ok := parseFlagSpec(strings.TrimSpace(spec))
				if !ok || notFlags[flag.Name] || (flag.Name == "-h" && flag.Short == "") {
					lastFlag = nil
					continue
				}
				flag.Description = desc
				lastFlag = &HelpFlag{CLIFlag: flag, Global: sec.global}
				dup := false
				for _, f := range page.Flags {
					if f.Name == flag.Name {
						dup = true
					}
				}
				if !dup {
					page.Flags = append(page.Flags, lastFlag)
				}
				continue
			}
			lastFlag = nil
			rowIndent = indent
			if sec.kind == sectionFlags || sec.kind == sectionPositional {
				lastCommand = nil
				continue
			}
			row := bullet.ReplaceAllString(dollarPrompt.ReplaceAllString(text, ""), "")
			nameColumn, desc := splitRow(row)
			if desc == "" {
				if n, d, ok := singleSpaceRow(row); ok {
					nameColumn, desc = n, d
				} else if sec.kind == sectionMaybeCommands || whitespace.MatchString(strings.TrimSpace(argTail.ReplaceAllString(nameColumn, ""))) {
					lastCommand = nil
					continue
				}
			}
			if sec.kind == sectionMaybeCommands && !startsUpper.MatchString(desc) {
				lastCommand = nil
				continue
			}
			if name := commandName(nameColumn, skipSet); name != "" {
				addCommand(name, desc)
			} else {
				lastCommand = nil
			}
		}
	}

	page.Description = paragraph(intro)
	if page.Description == "" {
		page.Description = paragraph(description)
	}
	page.Usage = strings.Join(usage, "\n")
	return page
}

func paragraph(lines []string) string {
	var first []string
	for _, line := range lines {
		if line == "" {
			if len(first) > 0 {
				break
			}
			continue
		}
		first = append(first, line)
	}
	return strings.TrimSpace(strings.Join(first, " "))
}
