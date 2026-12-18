package run

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

type Progress interface {
	Start(total int, agents []types.AgentID, parallel int)
	Finished(result types.RunResult, done, total int)
	Note(text string)
}

type silent struct{}

func (silent) Start(int, []types.AgentID, int)    {}
func (silent) Finished(types.RunResult, int, int) {}
func (silent) Note(string)                        {}

var Silent Progress = silent{}

type stream struct {
	mu    sync.Mutex
	w     io.Writer
	color bool
}

// StreamProgress writes one line per finished run, colored when color is set.
func StreamProgress(w io.Writer, color bool) Progress { return &stream{w: w, color: color} }

func (s *stream) paint(code, text string) string {
	if !s.color {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s *stream) write(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = io.WriteString(s.w, text)
}

func (s *stream) Start(total int, agents []types.AgentID, parallel int) {
	names := make([]string, len(agents))
	for i, a := range agents {
		names[i] = string(a)
	}
	s.write(fmt.Sprintf("Running %d run%s on %s, %d at a time\n", total, plural(total), strings.Join(names, ", "), max(1, min(parallel, total))))
}

func (s *stream) Finished(r types.RunResult, done, total int) {
	var word string
	switch {
	case r.Status == types.StatusTimedOut:
		word = s.paint("33", "timeout")
	case r.Status == types.StatusError:
		word = s.paint("31", "error  ")
	case r.Miss:
		word = s.paint("31", "miss   ")
	default:
		word = s.paint("32", "ok     ")
	}
	width := len(fmt.Sprint(total))
	counter := s.paint("2", fmt.Sprintf("[%*d/%d]", width, done, total))
	why := ""
	if r.Status == types.StatusError && r.Error != "" {
		why = ": " + strings.SplitN(r.Error, "\n", 2)[0]
	}
	s.write(fmt.Sprintf("%s %s %s (%s)%s\n", counter, word, label(r.Run), seconds(time.Duration(r.DurationMs)*time.Millisecond), why))
}

func (s *stream) Note(text string) { s.write(text + "\n") }

func label(r types.Run) string {
	out := fmt.Sprintf("%s %s on %s", r.Kind, r.ItemID, r.Agent)
	if r.Sample > 0 {
		out += fmt.Sprintf(" #%d", r.Sample+1)
	}
	return out
}

func seconds(d time.Duration) string {
	ms := d.Milliseconds()
	if ms >= 60_000 {
		return fmt.Sprintf("%dm%ds", ms/60_000, (ms%60_000+500)/1000)
	}
	return fmt.Sprintf("%ds", (ms+500)/1000)
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
