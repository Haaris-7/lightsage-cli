package docker

import (
	"os"
	"strings"
)

const (
	RuntimeImageRepo = "ghcr.io/lightsagehq/lightsage-runtime"
	BoxHome          = "/home/node"
	BoxWorkdir       = "/workspace"
)

// ImageTag is the runtime image version this CLI runs; releases set it with -ldflags.
var ImageTag = "0.0.0"

func DefaultImage() string { return RuntimeImageRepo + ":" + ImageTag }

// RuntimeImage is the image each run starts from; LIGHTSAGE_IMAGE overrides it.
func RuntimeImage(getenv func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	if v := strings.TrimSpace(getenv("LIGHTSAGE_IMAGE")); v != "" {
		return v
	}
	return DefaultImage()
}
