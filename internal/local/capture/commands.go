package capture

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

var (
	browserLogin       = regexp.MustCompile(`(?i)open(?:ing)? (?:the following url |this url |a |the )?(?:in )?(?:your |a |the )?browser|press enter to open|visit .{0,120}to (?:authenticate|log ?in|sign ?in|complete)|waiting for (?:authentication|authorization|login|you to (?:log|sign) ?in|browser)|device code|enter (?:the|this) code|pairing code|complete (?:the )?(?:login|sign[- ]?in|authentication) in (?:your|the) browser`)
	inputPrompt        = regexp.MustCompile(`(?i)press (?:enter|return|any key)|\(y/n\)|\[y/n\]|\? \(y/n\)|\[Y/n\]|\[y/N\]|waiting for (?:input|confirmation)|are you sure\?|enter (?:your |an? )?(?:password|passphrase|api key|token|email|username)|select an option|use arrow keys|\? .{1,80}›`)
	noTTY              = regexp.MustCompile(`(?i)not a tty|inappropriate ioctl for device|stdin is not a terminal|no tty present|input device is not a tty|requires an interactive terminal|cannot prompt|non-interactive mode`)
	interactiveCommand = regexp.MustCompile(`(?i)\b(?:login|log-in|signin|sign-in|auth|init|configure|setup|onboard)\b`)
	loginCommand       = regexp.MustCompile(`(?i)\b(?:log-?in|sign-?in|auth)\b`)
)

// BlockingPrompt says why a command looks stuck waiting on a person: "login", "input", "tty", or "".
func BlockingPrompt(cmd, output string, exitCode *int, timedOut bool) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) > 5 {
		lines = lines[len(lines)-5:]
	}
	tail := strings.Join(lines, "\n")
	unfinished := timedOut || exitCode == nil || *exitCode == 130 || *exitCode == 143
	failed := exitCode == nil || *exitCode != 0
	switch {
	case noTTY.MatchString(output):
		return "tty"
	case browserLogin.MatchString(output) && (unfinished || failed || browserLogin.MatchString(tail)):
		return "login"
	case inputPrompt.MatchString(tail) && (unfinished || failed):
		return "input"
	case timedOut && interactiveCommand.MatchString(cmd):
		if loginCommand.MatchString(cmd) {
			return "login"
		}
		return "input"
	}
	return ""
}

type HTTPCall struct {
	Method string
	URL    string
	Status *int
}

// SplitShell splits a shell line into the commands joined by &&, ||, ;, | or newlines, outside quotes.
func SplitShell(cmd string) []string {
	parts := []string{}
	var current strings.Builder
	var quote byte
	flush := func() {
		if s := strings.TrimSpace(current.String()); s != "" {
			parts = append(parts, s)
		}
		current.Reset()
	}
	for i := 0; i < len(cmd); i++ {
		ch := cmd[i]
		if quote != 0 {
			if ch == '\\' && quote == '"' {
				current.WriteByte(ch)
				if i+1 < len(cmd) {
					current.WriteByte(cmd[i+1])
				}
				i++
				continue
			}
			if ch == quote {
				quote = 0
			}
			current.WriteByte(ch)
			continue
		}
		if ch == '\'' || ch == '"' {
			quote = ch
			current.WriteByte(ch)
			continue
		}
		next := byte(0)
		if i+1 < len(cmd) {
			next = cmd[i+1]
		}
		if ch == '\n' || ch == ';' || ch == '|' || (ch == '&' && next == '&') {
			flush()
			if (ch == '|' || ch == '&') && next == ch {
				i++
			}
			continue
		}
		current.WriteByte(ch)
	}
	flush()
	return parts
}

var wordPattern = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"|'([^']*)'|(\S+)`)

// ShellWords splits one command into words, honouring quotes.
func ShellWords(cmd string) []string {
	words := []string{}
	for _, m := range wordPattern.FindAllStringSubmatchIndex(cmd, -1) {
		for g := 1; g <= 3; g++ {
			if m[2*g] >= 0 {
				words = append(words, cmd[m[2*g]:m[2*g+1]])
				break
			}
		}
	}
	return words
}

var (
	statusLine = regexp.MustCompile(`(?m)^HTTP/[\d.]+\s+(\d{3})\b`)
	wgetStatus = regexp.MustCompile(`awaiting response\.\.\.\s*(\d{3})|ERROR (\d{3})`)
	writeOut   = regexp.MustCompile(`%\{(?:http_code|response_code)\}`)
	numberRun  = regexp.MustCompile(`[\d.]+`)
	statusCode = regexp.MustCompile(`^[1-5]\d\d$`)
)

func lastMatch(re *regexp.Regexp, text string) *int {
	var status *int
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		v := m[1]
		if v == "" && len(m) > 2 {
			v = m[2]
		}
		n, _ := strconv.Atoi(v)
		status = &n
	}
	return status
}

func statusFromOutput(segment, output string) *int {
	if s := lastMatch(statusLine, output); s != nil {
		return s
	}
	if writeOut.MatchString(segment) {
		var last *int
		for _, tok := range numberRun.FindAllString(output, -1) {
			if statusCode.MatchString(tok) {
				n, _ := strconv.Atoi(tok)
				last = &n
			}
		}
		if last != nil {
			return last
		}
	}
	return lastMatch(wgetStatus, output)
}

var (
	isURLWord     = regexp.MustCompile(`^https?://`)
	inlineMethod  = regexp.MustCompile(`^-X[A-Z]+$`)
	dataFlag      = regexp.MustCompile(`^(?:-d|--data(?:-raw|-binary|-urlencode)?|--json|-F|--form)$`)
	hostPathWord  = regexp.MustCompile(`^[\w.-]+(?::\d+)?/`)
	httpieData    = regexp.MustCompile(`^[\w-]+(?::=|=)`)
	httpieMethods = map[string]bool{"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "HEAD": true, "OPTIONS": true}
	httpProgram   = regexp.MustCompile(`^(?:\S*/)?(?:curl|wget|http|https|xh)\b`)
	fetchCall     = regexp.MustCompile("\\bfetch\\(\\s*[`'\"](https?://[^`'\"]+)[`'\"]\\s*(?:,\\s*\\{[^}]*?method\\s*:\\s*[`'\"](\\w+)[`'\"])?")
	pyCall        = regexp.MustCompile(`(?i)\b(?:requests|httpx|session|client)\.(get|post|put|patch|delete|head)\(\s*[f]?['"](https?://[^'"]+)['"]`)
	localURL      = regexp.MustCompile(`localhost|127\.0\.0\.1`)
)

func parseCurl(words []string) (string, string, bool) {
	method, u := "", ""
	hasData := false
	for i := 1; i < len(words); i++ {
		w := words[i]
		next := func() string {
			i++
			if i < len(words) {
				return words[i]
			}
			return ""
		}
		switch {
		case w == "-X" || w == "--request":
			method = next()
		case inlineMethod.MatchString(w):
			method = w[2:]
		case strings.HasPrefix(w, "--request="):
			method = strings.SplitN(w, "=", 2)[1]
		case dataFlag.MatchString(w):
			hasData = true
			i++
		case w == "-I" || w == "--head":
			if method == "" {
				method = "HEAD"
			}
		case isURLWord.MatchString(w):
			if u == "" {
				u = w
			}
		case w == "--url":
			if v := next(); v != "" {
				u = v
			}
		}
	}
	if u == "" {
		return "", "", false
	}
	if method == "" {
		method = "GET"
		if hasData {
			method = "POST"
		}
	}
	return strings.ToUpper(method), u, true
}

func parseHTTPie(words []string) (string, string, bool) {
	method, u := "", ""
	hasData := false
	for _, w := range words[1:] {
		if strings.HasPrefix(w, "-") {
			continue
		}
		switch {
		case method == "" && u == "" && httpieMethods[strings.ToUpper(w)] && w == strings.ToUpper(w):
			method = w
		case u == "":
			if isURLWord.MatchString(w) {
				u = w
			} else if hostPathWord.MatchString(w) {
				u = "https://" + w
			} else {
				return "", "", false
			}
		case httpieData.MatchString(w):
			hasData = true
		}
	}
	if u == "" {
		return "", "", false
	}
	if method == "" {
		method = "GET"
		if hasData {
			method = "POST"
		}
	}
	return method, u, true
}

// HTTPCallsInCommand finds the HTTP requests a shell command makes with curl, wget, HTTPie, fetch or Python clients.
func HTTPCallsInCommand(cmd, output string) []HTTPCall {
	calls := []HTTPCall{}
	segments := SplitShell(cmd)
	httpSegments := 0
	for _, s := range segments {
		if httpProgram.MatchString(s) {
			httpSegments++
		}
	}
	single := httpSegments == 1
	for _, segment := range segments {
		words := ShellWords(segment)
		if len(words) == 0 {
			continue
		}
		program := path.Base(words[0])
		var method, u string
		ok := false
		switch program {
		case "curl":
			method, u, ok = parseCurl(words)
		case "wget":
			for _, w := range words {
				if isURLWord.MatchString(w) {
					u, ok = w, true
					break
				}
			}
			method = "GET"
			for _, w := range words {
				if strings.HasPrefix(w, "--post") {
					method = "POST"
				}
			}
		case "http", "https", "xh":
			method, u, ok = parseHTTPie(words)
		}
		if ok {
			call := HTTPCall{Method: method, URL: u}
			if single {
				call.Status = statusFromOutput(segment, output)
			}
			calls = append(calls, call)
		}
	}
	for _, m := range fetchCall.FindAllStringSubmatch(cmd, -1) {
		method := "GET"
		if m[2] != "" {
			method = strings.ToUpper(m[2])
		}
		calls = append(calls, HTTPCall{Method: method, URL: m[1]})
	}
	for _, m := range pyCall.FindAllStringSubmatch(cmd, -1) {
		calls = append(calls, HTTPCall{Method: strings.ToUpper(m[1]), URL: m[2]})
	}
	out := []HTTPCall{}
	for _, c := range calls {
		if len(ExtractURLs(c.URL)) > 0 || localURL.MatchString(c.URL) {
			out = append(out, c)
		}
	}
	return out
}

var wrapperWord = regexp.MustCompile(`^(?:\w+=\S*|sudo|env|time|exec|command|npx|-y|--yes|bunx|pnpm|dlx|uvx|pipx|run)$`)

// ProgramOf is the program a command runs, skipping env assignments and wrappers like npx or sudo.
func ProgramOf(cmd string) string {
	words := ShellWords(cmd)
	i := 0
	for i < len(words) && wrapperWord.MatchString(words[i]) {
		i++
	}
	if i >= len(words) {
		return ""
	}
	return path.Base(words[i])
}
