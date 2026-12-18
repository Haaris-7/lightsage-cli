package ids

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

func Run(kind types.RunKind, itemID string, agent types.AgentID, sample int) string {
	return fmt.Sprintf("%s.%s.%s.%d", kind, itemID, strings.Replace(string(agent), ":", "_", 1), sample)
}

// Session sorts by time: `20261214T130512Z-a1b2`.
func Session(now time.Time) string {
	b := make([]byte, 2)
	_, _ = rand.Read(b)
	return now.UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(b)
}

func ISO(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }
