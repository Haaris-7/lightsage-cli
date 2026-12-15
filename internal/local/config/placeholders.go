package config

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

var (
	placeholder       = regexp.MustCompile(`\bTODO\b`)
	domainPlaceholder = regexp.MustCompile(`(?i)\btodo\b`)
)

// placeholders reports every value that still holds a TODO from `lightsage draft --template`.
func (v *validator) placeholders(value reflect.Value, path, field string) {
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !value.IsNil() {
			v.placeholders(value.Elem(), path, field)
		}
	case reflect.Struct:
		t := value.Type()
		for i := 0; i < t.NumField(); i++ {
			name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
			if name == "" || name == "-" {
				continue
			}
			v.placeholders(value.Field(i), joinPath(path, name), name)
		}
	case reflect.Slice:
		for i := 0; i < value.Len(); i++ {
			v.placeholders(value.Index(i), joinPath(path, fmt.Sprint(i)), field)
		}
	case reflect.String:
		s := value.String()
		pattern := placeholder
		if field == "domain" {
			pattern = domainPlaceholder
		}
		if pattern.MatchString(s) {
			v.error(path, "Replace the placeholder %q with a real value", s)
		}
	}
}

func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}
