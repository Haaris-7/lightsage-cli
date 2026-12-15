package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const OutsidePathsFlag = "--allow-outside-paths"

func real(file string) string {
	if r, err := filepath.EvalSymlinks(file); err == nil {
		return r
	}
	parent := filepath.Dir(file)
	if parent == file {
		return file
	}
	return filepath.Join(real(parent), filepath.Base(file))
}

func resolve(baseDir, value string) string {
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	abs, _ := filepath.Abs(filepath.Join(baseDir, value))
	return abs
}

// IsInsideDir says whether value, resolved from baseDir with symlinks followed, stays inside baseDir.
func IsInsideDir(baseDir, value string) bool {
	absBase, _ := filepath.Abs(baseDir)
	base := real(absBase)
	full := real(resolve(baseDir, value))
	rel, err := filepath.Rel(base, full)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel))
}

func OutsidePathMessage(value string) string {
	return fmt.Sprintf("%s is outside the config's folder. Move it inside, or pass %s if you trust this config", value, OutsidePathsFlag)
}

// ResolvePath resolves value from baseDir; it fails when value leaves baseDir and outside paths aren't allowed.
func ResolvePath(baseDir, value string, allowOutside bool) (string, error) {
	if !allowOutside && !IsInsideDir(baseDir, value) {
		return "", fmt.Errorf("%s", OutsidePathMessage(value))
	}
	return resolve(baseDir, value), nil
}

func exists(p string) (os.FileInfo, bool) {
	info, err := os.Stat(p)
	return info, err == nil
}
